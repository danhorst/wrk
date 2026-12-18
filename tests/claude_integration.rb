# frozen_string_literal: true

# Opt-in host probe. Claude runs initialization only, never a model turn.
# The temporary observer reports classifications, never the host payload.
require 'json'
require 'open3'
require 'shellwords'
require 'tmpdir'

claude = File.realpath(ENV.fetch('CLAUDE_BIN'))
Dir.mktmpdir('wrk-claude-') do |tmp|
  home = File.realpath(tmp)
  profile = File.join(home, 'custom profile')
  checkout = File.join(home, 'fixture')
  bin = File.join(home, 'bin')
  [profile, checkout, bin].each { |dir| Dir.mkdir(dir, 0o700) }
  handler = File.join(bin, 'advisory')
  system('go', 'build', '-o', handler, './internal/advisory/cmd',
         chdir: File.expand_path('..', __dir__), exception: true)
  env = {
    'HOME' => home, 'TMPDIR' => home, 'CLAUDE_CONFIG_DIR' => profile,
    'PATH' => "#{bin}:/usr/bin:/bin", 'SHELL' => '/bin/sh',
    'CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC' => '1', 'DISABLE_AUTOUPDATER' => '1',
    'ANTHROPIC_BASE_URL' => 'http://127.0.0.1:1'
  }
  run = lambda do |extra, *args|
    Open3.popen3(env.merge(extra), claude, *args, chdir: checkout, unsetenv_others: true, pgroup: true) do |i, o, e, wait|
      i.close
      readers = [o, e].map { |stream| Thread.new { stream.read } }
      unless wait.join(15)
        Process.kill('KILL', -wait.pid)
        raise 'Claude initialization timed out'
      end
      output = readers.map(&:value).join
      raise 'Claude command failed' unless wait.value.success?
      raise 'unexpected canary disclosure' if output.include?('WRK_CANARY')
      output
    end
  end
  puts run.call({}, '--version').strip

  observer = File.join(bin, 'observe')
  File.write(observer, <<~'SH', perm: 0o700)
    #!/bin/sh
    set -eu
    handler="$HOME/bin/advisory"
    case "$FIXTURE" in
      missing) if command -v wrk >/dev/null; then exit 1; fi ;;
      2.*) test "$(command -v wrk)" = "$HOME/bin/wrk" ;;
    esac
    case "$FIXTURE" in
      malformed) result=$(printf 'WRK_CANARY' | "$handler" claude SessionStart) ;;
      stalled) result=$(/bin/sleep 3 | "$handler" claude SessionStart) ;;
      *) result=$("$handler" claude SessionStart) ;;
    esac
    case "$result" in
      *WRK_CANARY*) tag=leak ;;
      *"recover the exact current instructions"*) tag=reminder ;;
      "") tag=silent ;;
      *) tag=unexpected ;;
    esac
    echo "$tag" >> "$HOME/events"
    printf %s "$result"
  SH
  settings = File.join(profile, 'settings.json')
  hook = lambda { |command| {type: 'command', command: command, timeout: 6} }
  unrelated = hook.call('echo unrelated >> "$HOME/events"')
  configure = lambda do |entries|
    File.write(settings, JSON.generate(hooks: {SessionStart: [{matcher: 'startup', hooks: entries}]}))
  end
  configure.call([unrelated, hook.call(Shellwords.escape(observer))])
  events = File.join(home, 'events')
  check = lambda do |flag, mode, expected|
    File.write(events, '')
    run.call({'WRK_ASSIGNED' => flag, 'FIXTURE' => mode}, '--init-only', '--setting-sources', 'user')
    actual = File.readlines(events, chomp: true).sort
    raise "unexpected events for #{mode}: #{actual.inspect}" unless actual == ['unrelated', expected].compact.sort
    raise 'advisory called wrk' if File.exist?(File.join(home, 'probed'))
  end
  check.call(nil, 'missing', 'silent')
  check.call('1', 'missing', 'reminder')
  %w[2.6.0 2.5.1].each do |version|
    File.write(File.join(bin, 'wrk'), "#!/bin/sh\necho probe >> \"$HOME/probed\"\necho wrk #{version}\n", perm: 0o700)
    # Prove that the older binary would leave evidence if called.
    probe = File.join(home, 'probed')
    version_out, status = Open3.capture2(env, 'wrk', '--version', unsetenv_others: true, chdir: checkout)
    raise 'inactive wrk sentinel' unless status.success? && version_out.strip == "wrk #{version}" && File.exist?(probe)
    File.unlink(probe)
    check.call('1', version, 'reminder')
  end
  check.call('invalid', 'invalid', 'silent')
  check.call('1', 'malformed', 'silent')
  check.call('1', 'stalled', 'silent')
  configure.call([unrelated])
  check.call('1', 'removed', nil)
  puts 'PASS startup isolation, missing and older wrk, malformed and stalled input, unrelated hook after removal'
end

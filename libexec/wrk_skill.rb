# frozen_string_literal: true

require "fileutils"
require "json"

# Homebrew substitutes its stable opt path so links follow keg upgrades.
SKILL_ROOT = nil
SKILL_NAME = "wrk-workspaces"
HARNESSES = %w[codex claude copilot].freeze
MINIMUM_VERSION = [2, 6, 0].freeze
PROBE_SECONDS = 5

def monotonic_time
  Process.clock_gettime(Process::CLOCK_MONOTONIC)
end

def remaining_time(deadline)
  remaining = deadline - monotonic_time
  raise "The wrk compatibility probe exceeded five seconds." unless remaining.positive?

  remaining
end

def terminate_probe(pid)
  # The child may still be between fork and setsid when the deadline expires.
  begin
    Process.kill("KILL", -pid)
  rescue Errno::ESRCH
    begin
      Process.kill("KILL", pid)
    rescue Errno::ESRCH
      # The probe exited while we were sending the signal.
    end
  end
  Process.waitpid(pid)
end

def probe(executable, flags, deadline)
  remaining_time(deadline)
  reader, writer = IO.pipe
  pid = fork do
    reader.close
    Process.setsid
    exec(executable, *flags, in: File::NULL, out: writer, err: File::NULL)
  rescue SystemCallError
    exit!(127)
  end
  writer.close

  output = +""
  loop do
    unless IO.select([reader], nil, nil, remaining_time(deadline))
      raise "The wrk compatibility probe exceeded five seconds."
    end

    chunk = reader.readpartial(4096)
    output << chunk
  rescue EOFError
    break
  end

  until (waited = Process.waitpid2(pid, Process::WNOHANG))
    sleep([remaining_time(deadline), 0.01].min)
  end
  pid = nil
  remaining_time(deadline)
  raise "wrk #{flags.join(' ')} failed." unless waited.last.success?

  output.strip
ensure
  reader&.close
  writer&.close unless writer&.closed?
  terminate_probe(pid) if pid
end

def verify_package(executable)
  deadline = monotonic_time + PROBE_SECONDS
  version = /\Awrk ([0-9]+)\.([0-9]+)\.([0-9]+)\z/.match(probe(executable, ["--version"], deadline))
  if !version || (version.captures.map(&:to_i) <=> MINIMUM_VERSION).negative?
    raise "The wrk workspace skill requires a packaged release of wrk 2.6.0 or later."
  end

  capabilities = JSON.parse(probe(executable, %w[--capabilities --json], deadline))
  unless capabilities.is_a?(Hash) && capabilities["schema_version"].eql?(1) &&
         capabilities["operation"] == "capabilities" && capabilities["result"] == "capabilities" &&
         capabilities["ok"] == true && capabilities["runtime_setup"] == false &&
         %w[repository workspace error].all? { |key| capabilities.key?(key) && capabilities[key].nil? } &&
         capabilities["operations"].is_a?(Array) &&
         (%w[ensure context register] - capabilities["operations"]).empty?
    raise "wrk did not advertise workspace protocol 1."
  end
rescue JSON::ParserError
  raise "wrk did not return valid capability JSON."
end

def owned_link?(link, target)
  File.readlink(link) == target
rescue Errno::EINVAL, Errno::ENOENT, Errno::ENOTDIR
  false
end

def install_skill(link, target)
  raise "The packaged skill is missing at #{target}." unless File.file?(File.join(target, "SKILL.md"))
  return if owned_link?(link, target)

  FileUtils.mkdir_p(File.dirname(link))
  begin
    File.symlink(target, link)
  rescue Errno::EEXIST
    warn "Preserving unrelated skill entry: #{link}" unless owned_link?(link, target)
  else
    puts "Linked wrk workspace skill: #{link} -> #{target}"
  end
end

def uninstall_skill(link, target)
  return unless owned_link?(link, target)

  File.unlink(link)
  puts "Removed wrk workspace skill link: #{link}"
rescue Errno::ENOENT
  # The link has already been removed.
end

def main(args)
  action, harness = args
  unless args == ["check"] || (args.length == 2 && %w[install uninstall].include?(action) && HARNESSES.include?(harness))
    warn "Usage: wrk skill check | wrk skill {install|uninstall} {codex|claude|copilot}"
    return 2
  end

  checkout_executable = File.expand_path("../wrk", __dir__)
  if File.file?(checkout_executable)
    executable = checkout_executable
    skill_root = SKILL_ROOT || File.expand_path("../skills", __dir__)
  else
    executable = File.expand_path("../bin/wrk", __dir__)
    skill_root = SKILL_ROOT || File.expand_path("skills", __dir__)
  end

  verify_package(executable) unless action == "uninstall"
  return 0 if action == "check"

  target = File.join(skill_root, SKILL_NAME)
  link = File.join(Dir.home, ".#{harness}", "skills", SKILL_NAME)
  if action == "install"
    install_skill(link, target)
  else
    uninstall_skill(link, target)
  end
  0
rescue SystemCallError, ArgumentError, RuntimeError => error
  warn "wrk: #{error.message}"
  1
end

exit main(ARGV)

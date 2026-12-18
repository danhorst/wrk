#!/usr/bin/env ruby
# frozen_string_literal: true

require 'fileutils'
require 'json'
require 'open3'
require 'rbconfig'
require 'securerandom'
require 'tmpdir'
require 'timeout'

# Exercise the public command against Homebrew Beads and Dolt with disposable stores.
class BeadsIntegration
  Result = Struct.new(:command, :stdout, :stderr, :status) do
    def exit_code
      status.exitstatus || 128 + status.termsig
    end

    def inspect
      "#{command.inspect}: exit #{exit_code}\n#{stdout}\n#{stderr}"
    end
  end

  def initialize(root)
    @root = File.realpath(root)
    @wrk = File.expand_path(ENV.fetch('WRK_BIN') { File.join(__dir__, '../wrk') })
    @home = path('home')
    Dir.mkdir(@home)
    @stores = path('stores')
    @other_stores = path('other-stores')
    @wrong_root = { 'BEADS_WORKSPACES' => @other_stores }
    @git = find_command('git')
    @brew = find_command('brew')
    @ruby = RbConfig.ruby
    tools_path = [@ruby, @git, @brew].map { |tool| File.dirname(tool) }
    @env = {
      'PATH' => (tools_path + %w[/usr/bin /bin]).uniq.join(File::PATH_SEPARATOR),
      'HOME' => @home,
      'XDG_CONFIG_HOME' => File.join(@home, '.config'),
      'BEADS_WORKSPACES' => @stores,
      'HOMEBREW_NO_AUTO_UPDATE' => '1',
      'HOMEBREW_NO_ANALYTICS' => '1'
    }
    @actor_a = "agent-#{SecureRandom.uuid}"
    @actor_b = "agent-#{SecureRandom.uuid}"
    @manual = 'Test Operator'
    @repositories = [path('repository-a'), path('repository-b')]
    @assigned = path('linked-worktree')
  end

  def assert(condition, detail = nil)
    return if condition

    raise "#{caller(1, 1).first}: assertion failed#{"\n#{detail.inspect}" unless detail.nil?}"
  end

  def path(name)
    File.join(@root, name)
  end

  def find_command(name)
    ENV.fetch('PATH').split(File::PATH_SEPARATOR).each do |directory|
      candidate = File.expand_path(name, directory)
      return candidate if File.file?(candidate) && File.executable?(candidate)
    end
    raise "#{name} is missing from PATH"
  end

  def invoke_command(*command, cwd: @root, routing: {}, deadline: 30, input: nil)
    Open3.popen3(@env.merge(routing), *command, chdir: cwd, unsetenv_others: true, pgroup: true) do |stdin, stdout, stderr, wait|
      stdin.write(input) if input
      stdin.close
      readers = [stdout, stderr].map { |stream| Thread.new { stream.read } }
      begin
        status = Timeout.timeout(deadline) { wait.value }
        Result.new(command, *readers.map(&:value), status)
      rescue Timeout::Error
        Process.kill('KILL', -wait.pid)
        raise "#{command.inspect} timed out after #{deadline}s"
      end
    end
  end

  def invoke(*args, **options)
    invoke_command(@wrk, 'beads', *args, deadline: 120, **options)
  end

  def run(*args, actor: @manual, name: 'synthetic', check: true, **options)
    result = invoke(name, '--actor', actor, *args, **options)
    assert(result.exit_code.zero?, result) if check
    result
  end

  def data(*args, **options)
    JSON.parse(run(*args, '--json', **options).stdout)
  end

  def create(title, *args)
    data('create', title, '--description', 'Disposable acceptance fixture', *args).fetch('id')
  end

  def show(task, **options)
    issues = data('show', task, **options)
    assert(issues.length == 1 && issues.first['id'] == task, issues)
    issues.first
  end

  def blocked?(task, actor, **options)
    flags = data('blocked', '--flags', actor: actor, input: "#{task}\n", **options)
    assert(flags.length == 1 && flags.first['id'] == task, flags)
    value = flags.first.fetch('is_blocked')
    assert([true, false].include?(value), flags)
    value
  end

  def ready
    data('ready', '--limit', '0').map { |item| item.fetch('id') }
  end

  def close(task, actor: @manual)
    current = show(task, actor: actor)
    data('close', task, '--reason', 'Synthetic completion', '--if-revision', current.fetch('revision'), actor: actor)
  end

  def claim(task, actor, **options)
    run('update', task, '--claim', '--json', actor: actor, **options)
  end

  def stop(**options)
    run('dolt', 'stop', check: false, **options)
  end

  def git_run(*args)
    identity = {
      'GIT_AUTHOR_NAME' => @manual, 'GIT_AUTHOR_EMAIL' => 'actor@example.invalid',
      'GIT_COMMITTER_NAME' => @manual, 'GIT_COMMITTER_EMAIL' => 'actor@example.invalid'
    }
    result = invoke_command(@git, *args, routing: identity)
    assert(result.exit_code.zero?, result)
  end

  def prepare_repositories
    @repositories.each do |repository|
      git_run('init', '--initial-branch=main', repository)
      git_run('-C', repository, 'commit', '--allow-empty', '-m', 'Synthetic base')
    end
    git_run('-C', @repositories.first, 'worktree', 'add', '-b', 'test/worker', @assigned)
  end

  def check_preflight
    expected = File.realpath(File.join(@stores, 'synthetic', '.beads'))
    wrong_store = File.realpath(File.join(@other_stores, 'synthetic', '.beads'))
    preflight_bin = path('preflight-bin')
    Dir.mkdir(preflight_bin)
    File.symlink(@ruby, File.join(preflight_bin, 'ruby'))
    brew_probe = File.join(preflight_bin, 'brew')
    @brew_touched = path('unexpected-brew')
    File.write(brew_probe, "#!/bin/sh\ntouch \"#{@brew_touched}\"\nexit 99\n")
    File.chmod(0o755, brew_probe)
    @no_brew = { 'PATH' => [preflight_bin, '/usr/bin', '/bin'].join(File::PATH_SEPARATOR) }
    File.symlink(File.dirname(wrong_store), File.join(@stores, 'escape'))
    store_escape = File.join(@stores, 'store-escape')
    Dir.mkdir(store_escape)
    File.symlink(wrong_store, File.join(store_escape, '.beads'))
    metadata_escape = File.join(@stores, 'metadata-escape', '.beads')
    FileUtils.mkdir_p(metadata_escape)
    File.symlink(File.join(wrong_store, 'metadata.json'), File.join(metadata_escape, 'metadata.json'))
    root_alias = path('root-alias')
    File.symlink(@stores, root_alias)
    @hostile = {
      'BEADS_ACTOR' => 'wrong-owner', 'BEADS_DIR' => wrong_store, 'BEADS_DOLT_SERVER_PORT' => '1',
      'BD_ACTOR' => 'wrong-owner', 'GIT_DIR' => File.join(@repositories.last, '.git'),
      'GIT_WORK_TREE' => @repositories.last, 'GIT_INDEX_FILE' => File.join(@repositories.last, '.git', 'index')
    }
    assert(stop.exit_code.zero?)
    stores = [expected, wrong_store]
    files_before = stores.map { |store| Dir.children(store).sort }
    assert(run('--resolve-store', routing: @no_brew.merge(@hostile)).stdout == "#{expected}\n")
    assert(run('--resolve-store', routing: @no_brew.merge(@wrong_root)).stdout == "#{wrong_store}\n")
    assert(run('--resolve-store', routing: @no_brew.merge('BEADS_WORKSPACES' => root_alias)).stdout == "#{expected}\n")
    %w[../synthetic missing escape store-escape metadata-escape].each do |name|
      rejected = run('--resolve-store', routing: @no_brew, name: name, check: false)
      assert(!rejected.exit_code.zero? && rejected.stdout.empty?, rejected)
    end
    rejected_calls = [
      %w[synthetic ready --json],
      ['synthetic', '--actor', '', 'ready'],
      ['synthetic', '--actor', "bad\nactor", 'ready'],
      ['synthetic', '--actor', "bad\u009f", 'ready'],
      ['synthetic', '--actor', "\xFF".b, 'ready'],
      ['synthetic', '--actor', 'é' * 128, 'ready'],
      %w[synthetic --actor --json ready],
      ['synthetic', '--actor', @actor_a, 'ready', '--actor', @actor_b],
      ['synthetic', '--actor', @actor_a, 'ready', "--actor=#{@actor_b}"],
      ['synthetic', '--actor', @actor_a, 'ready', '--db=/tmp/unintended'],
      ['synthetic', '--actor', @actor_a, 'ready', '--database', 'other'],
      ['synthetic', '--actor', @actor_a, 'ready', '--global'],
      ['synthetic', '--actor', @actor_a, 'ready', '-qC/tmp/unintended'],
      ['synthetic', '--actor', @actor_a, '--resolve-store', '--json'],
      %w[synthetic --help ready --help=false]
    ]
    rejected_calls.each do |args|
      rejected = invoke(*args, routing: @no_brew.merge(@hostile))
      assert(!rejected.exit_code.zero? && rejected.stdout.empty?, rejected)
    end
    assert(!File.exist?(@brew_touched))
    assert(stores.map { |store| Dir.children(store).sort } == files_before)
    puts "PASS side-effect-free preflight and rejected input: #{expected}, #{wrong_store}"
    expected
  end

  def check_contexts(expected)
    contexts = [*@repositories, @assigned, @root]
    locations = contexts.map do |cwd|
      File.realpath(data('where', cwd: cwd, routing: @hostile).fetch('path'))
    end
    assert(locations.all?(expected), locations)
    assert(contexts.none? { |cwd| File.exist?(File.join(cwd, '.beads')) })
    puts 'PASS graph discovery from two fixture repositories and a linked worktree'
  end

  def check_claim(prerequisite)
    gate = Queue.new
    results = [[@actor_a, @assigned], [@actor_b, @repositories.last]].map do |actor, cwd|
      Thread.new do
        gate.pop
        [actor, claim(prerequisite, actor, cwd: cwd, check: false)]
      end
    end
    2.times { gate << true }
    results = results.map(&:value)
    puts "Independent claim exits: #{results.map { |actor, result| [actor, result.exit_code] }.inspect}"
    winners = results.select { |_, result| result.exit_code.zero? }.map(&:first)
    assert(winners.length == 1, results)
    winner = winners.first
    owned = show(prerequisite, actor: winner)
    assert(owned.values_at('assignee', 'status') == [winner, 'in_progress'], owned)
    assert(!ready.include?(prerequisite))
    claim(prerequisite, winner)
    winner
  end

  # Follow the manual gate in a disposable graph. Neither the advisory nor
  # workspace verification is responsible for reading or changing claims.
  def check_claim_recovery(task, actor)
    before = show(task, actor: actor)
    note = path('pending-evidence')
    File.write(note, "Pending evidence for #{task} by #{actor}", perm: 0o600)
    pending = File.read(note)
    expected = File.realpath(File.join(@stores, 'synthetic', '.beads'))
    # The two roots have identical graph names. Compare before invoking bd.
    [@wrong_root, {}].each do |route|
      store = run('--resolve-store', actor: actor, routing: @no_brew.merge(route)).stdout
      assert((store == "#{expected}\n") == route.empty?, store)
    end
    assert(!File.exist?(@brew_touched))

    # Let a real advisory invocation time out on an open input while the
    # worker has a pending note. Neither stopping nor timing out releases it.
    handler = path('advisory')
    system('go', 'build', '-o', handler, './internal/advisory/cmd',
           chdir: File.expand_path('..', __dir__), exception: true)
    env = @env.merge(@hostile).merge('WRK_ASSIGNED' => '1')
    %w[Stop SessionStart].each do |event|
      Open3.popen3(env, handler, 'claude', event, chdir: @assigned, unsetenv_others: true) do |input, out, err, wait|
        unless wait.join(5)
          Process.kill('KILL', wait.pid)
          raise "stalled #{event} handler"
        end
        assert(wait.value.success? && out.read.empty? && err.read.empty?)
        input.close
      end
      assert(show(task, actor: actor) == before)
    end

    assert(stop.exit_code.zero?)
    run('dolt', 'start')
    assert(run('--resolve-store', actor: actor).stdout == "#{expected}\n")
    after = show(task, actor: actor)
    assert(after == before, after)
    assert(after.values_at('id', 'assignee', 'status') == [task, actor, 'in_progress'])
    assert(!blocked?(task, actor))
    assert(File.read(note) == pending)
    assert([nil, []].include?(data('comments', task, actor: actor)))
    puts 'PASS live claim and pending evidence survived Stop, advisory timeout and graph restart'
  end

  def check_profile_lifecycle(task, actor)
    candidate = path('wrk candidate')
    system('go', 'build', '-ldflags', '-X main.version=2.7.0', '-o', candidate,
           './cmd/wrk', chdir: File.expand_path('..', __dir__), exception: true)
    before = show(task, actor: actor)
    assert(before.values_at('assignee', 'status') == [actor, 'in_progress'], before)
    %w[codex claude copilot].each do |host|
      %w[install check uninstall uninstall].each do |action|
        result = invoke_command(candidate, 'harness', action, host, cwd: @assigned)
        assert(result.exit_code.zero?, result)
      end
      after = show(task, actor: actor)
      assert(after == before, after)
    end
    puts 'PASS active claim survived harness installation and repeated removal in all three profiles'
  end

  def check_associations(task, actor)
    assignments = [[@assigned, @repositories.first, 'test/worker'],
                   [@repositories.last, @repositories.last, 'main']]
    assignments.map do |cwd, repo, branch|
      registration = invoke_command(@wrk, '--register', '--repo', cwd, '--expect-common-dir',
                                    File.join(repo, '.git'), '--expect-branch', branch, '--json', cwd: cwd)
      assert(registration.exit_code.zero?, registration)
      registered = JSON.parse(registration.stdout)
      rid = registered.fetch('repository').fetch('id')
      wid = registered.fetch('workspace').fetch('id')
      verified = invoke_command(@wrk, 'workspace', 'verify', '--path', cwd, '--branch', branch,
                                '--repository-id', rid, '--workspace-id', wid, '--json', cwd: cwd)
      assert(verified.exit_code.zero?, verified)
      result = JSON.parse(verified.stdout)
      assert(result.values_at('ok', 'operation', 'result', 'repository', 'workspace') ==
             [true, 'workspace.verify', 'matched', registered['repository'], registered['workspace']], result)
      expected = File.join(@stores, 'synthetic', '.beads')
      assert(run('--resolve-store', actor: actor, cwd: cwd).stdout == "#{expected}\n")
      issue = show(task, actor: actor, cwd: cwd)
      assert(issue.values_at('id', 'assignee', 'status') == [task, actor, 'in_progress'], issue)
      assert(!blocked?(task, actor, cwd: cwd))
      text = "#{actor} will test recovery in #{cwd} on #{branch}, repository #{rid}, workspace #{wid}"
      note = path('association')
      File.write(note, text, perm: 0o600)
      data('comments', 'add', task, '--file', note, '--author', actor, actor: actor, cwd: cwd)
      comments = data('comments', task, actor: actor, cwd: cwd)
      assert(comments.count { |item| item.values_at('author', 'text') == [actor, text] } == 1, comments)
      text
    end
  end

  def check_evidence(prerequisite, winner)
    note = path('handoff-note')
    File.write(note, "Actor #{winner}, fixture checkout #{@assigned}; synthetic acceptance evidence.")
    wrong = "#{@actor_b}-wrong"
    [['--author', wrong], ["--author=#{wrong}"], ['-a', wrong], ["-a#{wrong}"], ["-qa#{wrong}"]].each do |flags|
      attempt = run('comments', 'add', prerequisite, '--file', note, *flags,
                    actor: winner, routing: @no_brew, check: false)
      assert(!attempt.exit_code.zero? && attempt.stderr.include?('--author must match --actor'), attempt)
    end
    assert(!File.exist?(@brew_touched))
    missing = run('comments', 'add', prerequisite, '--file', path('missing-note'),
                  '--author', winner, actor: winner, check: false)
    assert(!missing.exit_code.zero?, missing)
    assert(show(prerequisite, actor: winner)['status'] == 'in_progress')
    assert([nil, []].include?(data('comments', prerequisite, actor: winner)))
    associations = check_associations(prerequisite, winner)
    data('comments', 'add', prerequisite, '--file', note, '--author', winner, actor: winner)
    comments = data('comments', prerequisite, actor: winner)
    assert(comments.any? { |item| item.values_at('author', 'text') == [winner, File.read(note)] }, comments)
    assert((associations - comments.map { |item| item.fetch('text') }).empty?, comments)
    puts 'PASS one owner verified and associated two repositories before posting evidence'
    before_close = show(prerequisite, actor: winner)
    assert(before_close.values_at('assignee', 'status') == [winner, 'in_progress'], before_close)
    run('close', prerequisite, '--reason', 'Evidence verified', '--if-revision',
        before_close.fetch('revision'), '--json', actor: winner)
    # Model a lost response by taking the next decision from task readback.
    assert(show(prerequisite, actor: winner)['status'] == 'closed')
    comments
  end

  def check_reassignment
    reassigned = create('Guarded close conflict after reassignment')
    claim(reassigned, @actor_a)
    snapshot = show(reassigned, actor: @actor_a)
    run('update', reassigned, '-a', @actor_b, actor: @actor_a)
    stale = run('close', reassigned, '--reason', 'Stale evidence', '--if-revision',
                snapshot.fetch('revision'), '--json', actor: @actor_a, check: false)
    assert(stale.exit_code == 13, stale)
    current = show(reassigned, actor: @actor_b)
    assert(current.values_at('assignee', 'status') == [@actor_b, 'in_progress'], current)
    reassigned
  end

  def check_dependencies
    parent = create('Open parent', '--type', 'epic')
    child = create('Child', '--parent', parent)
    assert(ready.include?(child))
    active = create('Assigned child', '--parent', parent)
    assert(ready.include?(active))
    claim(active, @actor_a)
    assert(!ready.include?(active))
    assert(!blocked?(active, @actor_a))
    external = create('External prerequisite')
    run('dep', 'add', parent, external, '--type', 'blocks')
    assert(!ready.include?(child))
    # An inherited blocker can change without releasing the existing claim.
    snapshot = show(active, actor: @actor_a)
    assert(snapshot.values_at('assignee', 'status') == [@actor_a, 'in_progress'], snapshot)
    assert(blocked?(active, @actor_a))
    assert(show(active, actor: @actor_a) == snapshot)
    close(external)
    assert(!blocked?(active, @actor_a))
    assert(ready.include?(child))
    rejected = run('dep', 'add', parent, child, '--type', 'blocks', check: false)
    assert(!rejected.exit_code.zero? && rejected.stderr.include?('close gate'), rejected)
    assert(ready.include?(child))
    graph = run('mermaid').stdout
    assert(graph.start_with?("flowchart TD\n") && graph.include?('-->|blocks|'), graph)
    assert(graph.include?('Optional Mapper') && graph.include?('parent-child'), graph)
    puts 'PASS direct dependencies, open parent and inherited blocker, Mermaid grouping'
    child
  end

  def check_workflow
    prerequisite = create('Shared identity contract', '--labels', 'race')
    core = create('Core acceptance')
    mapper = create('Optional Mapper')
    mapper_runtime = create('Optional Mapper runtime')
    publication = create('Candidate package validation')
    final = create('Distribution acceptance')
    run('dep', 'add', core, prerequisite, '--type', 'blocks')
    run('dep', 'add', mapper, mapper_runtime, '--type', 'blocks')
    run('dep', 'add', final, core, '--type', 'blocks')
    run('dep', 'add', final, publication, '--type', 'blocks')
    initial_ready = ready
    assert(([prerequisite, mapper_runtime, publication] - initial_ready).empty?, initial_ready)
    assert(([core, mapper, final] & initial_ready).empty?, initial_ready)

    winner = check_claim(prerequisite)
    check_claim_recovery(prerequisite, winner)
    check_profile_lifecycle(prerequisite, winner)
    comments = check_evidence(prerequisite, winner)
    after_close = ready
    assert(after_close.include?(core) && !after_close.include?(mapper) && !after_close.include?(final))
    close(core)
    assert(!ready.include?(final))
    close(publication)
    assert(ready.include?(final) && show(mapper)['status'] == 'open')
    reassigned = check_reassignment
    puts "PASS claim arbitration, verified comment, guarded close and reassignment: #{prerequisite}, #{reassigned}"

    child = check_dependencies
    assert(stop.exit_code.zero?)
    run('dolt', 'start')
    after = show(prerequisite, actor: winner)
    assert(after.values_at('assignee', 'status') == [winner, 'closed'], after)
    assert(data('comments', prerequisite, actor: winner) == comments)
    assert(show(reassigned, actor: @actor_b)['assignee'] == @actor_b)
    assert(([final, child] - ready).empty?)
    puts 'PASS server restart retained graph, claims, comment and ready state'

    backup = path('backup')
    run('backup', 'init', backup)
    run('backup', 'sync')
    run('update', prerequisite, '--append-notes', 'AFTER_BACKUP')
    run('backup', 'restore', backup, '--force')
    assert(!show(prerequisite)['notes'].to_s.include?('AFTER_BACKUP'))
    assert(data('comments', prerequisite, actor: winner) == comments)
    assert(ready.include?(final))
    puts 'PASS Dolt-native backup and restore retained graph and evidence'
  end

  def call
    prepare_repositories
    version = invoke('--version')
    assert(version.exit_code.zero?, version)
    puts version.stdout.strip
    dolt = invoke_command(@brew, '--prefix', 'dolt')
    assert(dolt.exit_code.zero?, dolt)
    dolt_version = invoke_command(File.join(dolt.stdout.strip, 'bin', 'dolt'), 'version')
    assert(dolt_version.exit_code.zero?, dolt_version)
    puts dolt_version.stdout.strip

    begin
      run('init')
      run('init', routing: @wrong_root)
      assert(stop(routing: @wrong_root).exit_code.zero?)
      assert(run('dolt', 'remote', 'list').stdout.include?('No remotes'))
      assert(!run('init', check: false).exit_code.zero?)
      expected = check_preflight
      check_contexts(expected)
      check_workflow
    ensure
      stop(routing: @wrong_root)
      stop
    end
  end
end

$stdout.sync = true
Dir.mktmpdir('beads-acceptance-') { |root| BeadsIntegration.new(root).call }

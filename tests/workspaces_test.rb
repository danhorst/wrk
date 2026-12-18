# frozen_string_literal: true

require "fileutils"
require "json"
require "minitest/autorun"
require "open3"
require "pathname"
require "rbconfig"
require "securerandom"
require "timeout"
require "tmpdir"

class WorkspacesTest < Minitest::Test
  WRK = File.realpath(ENV.fetch("WRK_BIN", File.expand_path("../wrk", __dir__)))
  COMMAND_TIMEOUT = 20
  UUID = /\A[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}\z/
  Result = Data.define(:args, :status, :stdout, :stderr)

  class Command
    attr_reader :pid

    def initialize(env, args, cwd:)
      @args = args.map(&:to_s)
      stdin, stdout, stderr, @waiter = Open3.popen3(env, *@args, unsetenv_others: true, chdir: cwd, pgroup: true)
      @pid = @waiter.pid
      stdin.close
      @stdout = read_in_background(stdout)
      @stderr = read_in_background(stderr)
    end

    def finished?
      !@waiter.alive?
    end

    def wait
      Timeout.timeout(COMMAND_TIMEOUT) { @waiter.value }
    end

    def result
      Timeout.timeout(COMMAND_TIMEOUT) do
        Result.new(@args, @waiter.value.exitstatus, @stdout.value, @stderr.value)
      end
    end

    def kill
      Process.kill("KILL", pid)
    end

    def stop
      return if [@waiter, @stdout, @stderr].none?(&:alive?)

      begin
        Process.kill("KILL", -pid)
      rescue Errno::ESRCH
        # All members of the process group have already exited.
      end
      result
    end

    private

    def read_in_background(stream)
      Thread.new do
        stream.binmode.read.force_encoding(Encoding::UTF_8)
      ensure
        stream.close
      end
    end
  end

  def setup
    @commands = []
    @root = Pathname.new(Dir.mktmpdir("wrk-workspaces-")).realpath
    @home = @root / "home"
    @home.mkdir
    @bin = @root / "bin"
    @bin.mkdir
    @git = find_command("git")
    File.symlink(@git, @bin / "git")
    File.symlink(find_command("bash"), @bin / "bash")
    File.symlink(RbConfig.ruby, @bin / "ruby")
    @env = {
      "HOME" => @home.to_s,
      "XDG_CONFIG_HOME" => (@home / ".config").to_s,
      "PATH" => [@bin, "/usr/bin", "/bin"].join(File::PATH_SEPARATOR),
      "GIT_CONFIG_NOSYSTEM" => "1",
      "GIT_CONFIG_GLOBAL" => File::NULL,
      "GIT_TERMINAL_PROMPT" => "0",
      "GIT_AUTHOR_NAME" => "Test Worker",
      "GIT_AUTHOR_EMAIL" => "test@example.invalid",
      "GIT_COMMITTER_NAME" => "Test Worker",
      "GIT_COMMITTER_EMAIL" => "test@example.invalid",
      "WRK_PROJECT_ROOT" => (@home / "projects").to_s,
      "WRK_WORKTREE_ROOT" => (@home / "default-worktrees").to_s,
      "WRK_BACKEND" => "aoe"
    }
    @repo = init_repo("source")
    @other = init_repo("other")
    @repo_record = @repo / ".git" / "wrk" / "repository.json"
    @destination = @root / "assigned" / SecureRandom.uuid / @repo.basename
    @branch = "codex/workspace"
  end

  def teardown
    @commands.reverse_each(&:stop)
  ensure
    FileUtils.remove_entry(@root) if @root&.exist?
  end

  def test_b0_linked_project_and_repository_failure
    org = Pathname(@env.fetch("WRK_PROJECT_ROOT")) / "org"
    org.mkpath
    linked = org / "linked"
    git(@repo, "worktree", "add", "-b", "feature", linked)
    (org / "broken" / ".git").mkpath
    (org / "alias").make_symlink(linked)
    # Count porcelain queries even when multiple known paths share a common dir.
    (@bin / "git").unlink
    (@bin / "git").write(<<~'SH')
      #!/bin/sh
      case "$*" in
        *"worktree list --porcelain -z") echo query >> "$HOME/queries" ;;
      esac
      exec "$REAL_GIT" "$@"
    SH
    (@bin / "git").chmod(0o755)
    listing = wrk("--list", env: {"REAL_GIT" => @git, "WRK_BACKEND" => "tmux"})
    assert_equal 0, listing.status
    assert_equal ["query"], (@home / "queries").read.lines(chomp: true)
    assert_includes listing.stdout, "(discovery failed)"
    [linked, @repo].each do |path|
      assert_equal 1, listing.stdout.lines.count { |line| line.chomp.end_with?(path.to_s) }
    end
    refute @repo_record.exist?
  end

  def test_b0_discover_preview_and_inspect
    @env["WRK_BACKEND"] = "tmux"
    org = Pathname(@env.fetch("WRK_PROJECT_ROOT")) / "org"
    org.mkpath
    (org / "repo").make_symlink(@repo)
    (org / "alias").make_symlink(@repo)
    ensure_workspace
    outside = @root / "space 'tab\tand\nnewline" / "repo"
    detached = @root / "elsewhere" / "repo"
    git(@repo, "worktree", "add", "-b", "native", outside)
    git(@repo, "worktree", "add", "--detach", detached)
    (outside / "tracked").write("dirty\n")
    (@repo / ".env").write("SECRET=source\n")
    records = git(@repo, "worktree", "list", "--porcelain", "-z").split("\0").grep(/^worktree /)
    paths = records.map { |field| field.delete_prefix("worktree ").dump[1...-1] }
    assert_equal 4, paths.length
    listing = wrk("--list")
    assert_equal 0, listing.status
    paths.each { |path| assert_equal 1, listing.stdout.lines.count { |line| line.include?(path) }, listing.stdout }
    assert_includes listing.stdout, "(detached)"

    scripts = {
      "tree" => 'printf %s "$4" > "$HOME/preview"',
      "mise" => 'touch "$HOME/trusted"',
      "tmux" => <<~'SH',
        case "$1" in
          has-session) test "$3" = "=worker" ;;
          new-session) printf %s "$PWD" > "$HOME/opened"; echo "$4" > "$HOME/name"; echo '$42' ;;
          attach-session) echo "$*" > "$HOME/attached" ;;
        esac
      SH
      "fzf" => <<~'RUBY'
        rows = STDIN.binmode.readlines
        file = File.join(Dir.home, "rows")
        File.write(file, rows.join)
        row = rows.find { |line| line.include?("  native  ") } or exit 1
        id = row.split("\t").first
        case ENV["ACTION"]
        when "move"
          stale = File.join(Dir.home, "old")
          if File.exist?(stale)
            id = File.read(stale)
          else
            File.write(stale, id)
            system("git", "-C", ENV.fetch("SOURCE"), "worktree", "move", ENV.fetch("OLD"), ENV.fetch("NEW")) or exit 1
          end
        when "unknown"
          id = "0"
        else
          system(ARGV.fetch(ARGV.index("--preview") + 1).sub("{1}", id)) or exit 1
        end
        puts "ctrl-t", "#{id}\tmisleading display"
      RUBY
    }
    scripts.each do |name, script|
      tool = @bin / name
      tool.write("#!#{name == 'fzf' ? RbConfig.ruby : '/bin/sh'}\n#{script}\n")
      tool.chmod(0o755)
    end
    pick = lambda do |env|
      Timeout.timeout(15) do
        Open3.capture3(@env.merge(env), WRK, unsetenv_others: true, stdin_data: env.fetch("NAMES", "fresh\n"))
      end
    end
    _, stderr, status = pick.call({})
    assert status.success?, stderr
    rows = (@home / "rows").read.lines
    assert_equal 4, rows.size
    paths.each { |path| assert_equal 1, rows.count { |row| row.include?(path) } }
    assert rows.all? { |row| row.match?(/\A\d+\t[^\t]+\n\z/) }
    assert_equal outside.to_s, (@home / "preview").read
    assert_equal outside.to_s, (@home / "opened").read
    assert_equal "attach-session -t $42\n", (@home / "attached").read
    assert_equal "dirty\n", (outside / "tracked").read
    refute (@home / "trusted").exist?
    refute (outside / ".env").exist?
    refute worktree_record(outside).exist?
    refute worktree_record(detached).exist?

    # Reuse the selected path and exercise both live and trashed title collisions.
    aoe = @bin / "aoe"
    aoe.write(<<~'SH')
      #!/bin/sh
      case "$*" in
        "session list-trash") echo "  trashed  repo-trash" ;;
        "list --json") cat "$HOME/sessions" ;;
        *) echo "$*" >> "$HOME/unexpected"; exit 1 ;;
      esac
    SH
    aoe.chmod(0o755)
    (@home / "sessions").write(JSON.generate([
      {id: "active", title: "repo-live", path: outside.to_s},
      {id: "trashed", title: "repo-trash", path: outside.to_s}
    ]))
    (@home / "opened").unlink
    _, stderr, status = pick.call("WRK_BACKEND" => "aoe", "NAMES" => "worker\nlive\ntrash\nreview\n")
    assert status.success?, stderr
    assert_equal 3, stderr.scan("already in use").size
    assert_equal "review", (@home / "name").read.chomp
    assert_equal outside.to_s, (@home / "opened").read
    refute (@home / "unexpected").exist?
    refute (@home / "trusted").exist?
    refute worktree_record(outside).exist?

    (@home / "opened").unlink
    moved = @root / "moved"
    _, stderr, status = pick.call("ACTION" => "move", "SOURCE" => @repo.to_s, "OLD" => outside.to_s, "NEW" => moved.to_s)
    refute status.success?
    assert_includes stderr, "refreshing"
    assert_includes stderr, "unknown picker selection"
    assert_includes (@home / "rows").read, moved.to_s
    refute (@home / "opened").exist?
    refute pick.call("ACTION" => "unknown").last.success?
    refute (@home / "opened").exist?
    detached.rename(@root / "gone")
    listing = wrk("--list").stdout
    assert_includes listing, "#{detached} [unavailable]"
    assert_includes listing, moved.to_s
    assert_includes listing, @destination.to_s
  end

  def test_a1_headless_protocol_and_side_effect_boundary
    sentinel = @root / "unexpected-command"
    %w[fzf tmux aoe claude codex mise ssh ssh-add ssh-agent].each do |name|
      command = @bin / name
      command.write(<<~SH)
        #!/bin/sh
        printf '%s\n' "$0" >> "$WRK_TEST_SENTINEL"
        exit 99
      SH
      command.chmod(0o755)
    end
    @env["WRK_TEST_SENTINEL"] = sentinel.to_s
    @env["SSH_AUTH_SOCK"] = (@root / "test-ssh-socket").to_s
    %w[bd beads dolt].each { |name| assert_nil find_command(name, @env.fetch("PATH")) }

    version = wrk("--version")
    assert_equal 0, version.status, version.stderr
    assert_match(/\Awrk \d+\.\d+\.\d+(?:\+dev\.[0-9a-f]+(?:\.dirty)?)?\z/, version.stdout.strip)
    capabilities = envelope(wrk("--capabilities", "--json"), operation: "capabilities", result: "capabilities")
    assert_equal %w[context ensure register], capabilities.fetch("operations").sort
    assert_equal 1, capabilities.fetch("workspace_verify")
    assert_equal 1, capabilities.fetch("guarded_register")
    assert_equal false, capabilities["runtime_setup"]
    assert_nil capabilities["repository"]
    assert_nil capabilities["workspace"]

    bad_options = [
      [%w[--ensuer --json], nil],
      [%w[--context --json --json], "context"],
      [["--context", "--json", "--repo", @repo, "--repo", @other], "context"],
      [%w[--context --json --repo], "context"],
      [%w[--context --json --branch unneeded], "context"],
      [%w[--context --json --list], "context"],
      [%w[--ensure --context --json], nil],
      [%w[--context --context --json], "context"]
    ]
    bad_options.each do |args, operation|
      envelope(wrk(*args), operation: operation, status: 2, error: "usage")
    end
    missing_json = wrk("--context")
    assert_equal 2, missing_json.status
    assert_empty missing_json.stdout
    refute_empty missing_json.stderr.strip

    hook = @repo / ".git" / "hooks" / "post-checkout"
    hook.write(<<~SH)
      #!/bin/sh
      printf 'post-checkout\n' >> "$WRK_TEST_SENTINEL"
    SH
    hook.chmod(0o755)
    git(@repo, "remote", "add", "origin", "ssh://example.invalid/unavailable")
    (@repo / ".env").binwrite("secret=local-only\n")
    ensure_workspace
    context(@destination)
    register(@repo)
    refute_path_exists sentinel
    refute_path_exists @destination / ".env"
    refute_path_exists @destination / ".beads"
    assert_empty @home.children
  end

  def test_a2_create_reuse_move_and_recreate
    git(@repo, "branch", "local-base")
    git(@repo, "config", "branch.autoSetupMerge", "always")
    created = ensure_workspace(base: "local-base")
    assert_workspace(created, path: @destination, branch: @branch, kind: "linked", managed: true)
    assert_equal (@repo / ".git").to_s, created.dig("repository", "common_git_dir")
    assert_match UUID, created.dig("repository", "id")
    refute_equal created.dig("repository", "id"), created.dig("workspace", "id")
    assert_equal git(@repo, "rev-parse", "local-base"), git(@destination, "rev-parse", "HEAD")
    assert_empty git(@destination, "for-each-ref", "--format=%(upstream)", "refs/heads/#{@branch}")
    refute_path_exists @destination / ".beads"

    child = @destination / "subdir"
    child.mkdir
    (@destination / "tracked").binwrite("edited\0\n")
    (child / "untracked").binwrite("new\r\n")
    assert_equal created["workspace"], context(child)["workspace"]
    sibling = @root / "sibling"
    git(@repo, "worktree", "add", "-b", "sibling", sibling, "main")
    reused = ensure_workspace("reused", repo: sibling, base: "local-base")
    assert_equal created["workspace"], reused["workspace"]
    assert_equal created["repository"], reused["repository"]
    assert_equal "edited\0\n", (@destination / "tracked").binread
    assert_equal "new\r\n", (child / "untracked").binread

    moved = @root / "moved"
    git(@repo, "worktree", "move", @destination, moved)
    moved_context = context(moved / child.basename, explicit: true)
    assert_equal created["workspace"].merge("path" => moved.to_s), moved_context["workspace"]
    assert_equal created["repository"], moved_context["repository"]
    git(@repo, "worktree", "remove", "--force", moved)
    git(@repo, "worktree", "add", @destination, @branch)
    unmanaged = context(@destination)
    assert_workspace(unmanaged, path: @destination, branch: @branch, kind: "linked", managed: false)
    assert_equal created["repository"], unmanaged["repository"]
    (@destination / "tracked").binwrite("keep old checkout contents\n")
    registered = register(@destination)
    refute_equal created.dig("workspace", "id"), registered.dig("workspace", "id")
    assert_equal registered["workspace"], register(@destination, "already_registered")["workspace"]
    assert_equal "keep old checkout contents\n", (@destination / "tracked").binread
  end

  def test_a2_read_only_context_and_inherited_git_overrides
    outside = envelope(wrk("--context", "--json"), operation: "context", result: "not_in_repository")
    assert_nil outside["repository"]
    assert_nil outside["workspace"]
    unborn = init_repo("unborn", commit: false)
    git(@other, "checkout", "--detach")
    other_git = @other / ".git"
    original_index = (other_git / "index").binread
    original_refs = git(@other, "show-ref")
    overrides = {
      "GIT_DIR" => other_git.to_s,
      "GIT_WORK_TREE" => @other.to_s,
      "GIT_INDEX_FILE" => (other_git / "index").to_s,
      "GIT_OBJECT_DIRECTORY" => (other_git / "objects").to_s
    }
    [[@repo, "main", overrides], [unborn, nil, {}], [@other, nil, {}]].each do |repo, branch, env|
      git_dir = repo / ".git"
      index = git_dir / "index"
      before = [index.binread, index.mtime] if index.exist?
      info = context(repo, env: env)
      assert_workspace(info, path: repo, branch: branch, kind: "main", managed: false)
      assert_equal({ "id" => nil, "common_git_dir" => git_dir.to_s }, info["repository"])
      after = [index.binread, index.mtime] if index.exist?
      assert_optional_equal before, after
      refute_path_exists git_dir / "wrk"
    end

    registered = envelope(wrk("--register", "--repo", @repo, "--json", env: overrides, cwd: @other),
                          operation: "register", result: "registered")
    created = envelope(wrk(*ensure_args, env: overrides, cwd: @other), operation: "ensure", result: "created")
    assert_equal registered["repository"], created["repository"]
    assert_equal original_index, (other_git / "index").binread
    assert_equal original_refs, git(@other, "show-ref")
    refute_path_exists other_git / "wrk"
  end

  def test_a2_corrupt_records_and_backlinks_are_preserved
    created = ensure_workspace
    workspace_record = worktree_record(@destination)
    original_repo = @repo_record.binread
    original_workspace = workspace_record.binread
    backlink = workspace_record.dirname.dirname / "gitdir"
    original_backlink = backlink.binread
    cases = [
      [@repo_record, "not JSON\n"],
      [workspace_record, "{}\n"],
      [@repo_record, nil],
      [backlink, "/no/such/worktree/.git\n"]
    ]
    cases.each do |record, replacement|
      replacement ? record.binwrite(replacement) : record.unlink
      %w[context register].each do |operation|
        envelope(wrk("--#{operation}", "--repo", @destination, "--json"),
                 operation: operation, status: 4, error: "conflict")
      end
      conflict
      assert_optional_equal replacement, record.exist? ? record.binread : nil
      @repo_record.binwrite(original_repo)
      workspace_record.binwrite(original_workspace)
      backlink.binwrite(original_backlink)
    end
    assert_equal created["workspace"], context(@destination)["workspace"]
  end

  def test_a3_two_independent_preparations_converge
    calls = Array.new(2) { start_wrk(*ensure_args) }
    results = calls.map do |call|
      process = call.result
      if process.status == 5
        envelope(process, operation: "ensure", status: 5, error: "busy")
        process = wrk(*ensure_args)
      end
      result = JSON.parse(process.stdout).fetch("result")
      envelope(process, operation: "ensure", result: result)
    end
    first, second = results
    assert_equal %w[created reused], results.map { |value| value.fetch("result") }.sort
    assert_equal first["workspace"], second["workspace"]
    assert_equal first["repository"], second["repository"]
    registrations = git(@repo, "worktree", "list", "--porcelain").lines(chomp: true)
    assert_equal 1, registrations.count("worktree #{@destination}")
    assert_equal 1, registrations.count("branch refs/heads/#{@branch}")
    identity = JSON.parse(worktree_record(@destination).binread)
    assert_equal first.dig("workspace", "id"), identity["workspace_id"]
  end

  def test_a3_conflicting_workspace_destinations_and_branches
    created = ensure_workspace(branch: "codex/Café")
    branch = created.dig("workspace", "branch")
    commit = git(@destination, "rev-parse", "HEAD")
    other_path = @root / "elsewhere"
    conflict(path: other_path, branch: branch)
    conflict(path: other_path, branch: branch.upcase)
    conflict(path: other_path, branch: "codex/Cafe\u0301")
    refute_path_exists other_path
    conflict(path: @destination.dirname / @destination.basename.to_s.upcase, branch: branch)
    conflict(path: @other, branch: "codex/foreign")
    assert_equal "initial\n", (@other / "tracked").binread

    nonempty = @root / "nonempty"
    nonempty.mkdir
    (nonempty / "keep").binwrite("keep\0me")
    conflict(path: nonempty, branch: "codex/nonempty")
    assert_equal "keep\0me", (nonempty / "keep").binread

    copied = @root / "copied"
    FileUtils.cp_r(@destination, copied)
    conflict(path: copied, branch: "codex/copied")
    envelope(wrk("--context", "--repo", copied, "--json"),
             operation: "context", status: 4, error: "conflict")
    assert_equal (@destination / ".git").binread, (copied / ".git").binread

    unmanaged = @root / "unmanaged"
    git(@repo, "worktree", "add", "-b", "legacy", unmanaged, "main")
    conflict(path: unmanaged, branch: "legacy", base: nil)
    refute_path_exists worktree_record(unmanaged)

    symlink = @root / "alias"
    symlink.make_symlink(@destination)
    conflict(path: symlink / "nested" / "destination", branch: "codex/symlink")
    conflict(path: @destination / "nested", branch: "codex/nested")
    refute_path_exists @destination / "nested"
    assert_equal commit, git(@destination, "rev-parse", "HEAD")
    assert_equal created["workspace"], context(@destination)["workspace"]
  end

  def test_a3_existing_branch_and_creation_only_base
    git(@repo, "branch", @branch)
    conflict
    refute_path_exists @destination
    assert_equal git(@repo, "rev-parse", "main"), git(@repo, "rev-parse", @branch)
    ensure_workspace(base: nil)

    second_path = @root / "ephemeral-base"
    git(@repo, "branch", "ephemeral")
    args = { path: second_path, branch: "codex/second", base: "ephemeral" }
    created = ensure_workspace(**args)
    git(@repo, "branch", "-D", "ephemeral")
    assert_equal created["workspace"], ensure_workspace("reused", **args)["workspace"]
  end

  def test_a10_interrupted_git_child_retains_lock_until_completion
    command, release, completed = git_boundary("before")
    command.kill
    assert_equal Signal.list.fetch("KILL"), command.wait.termsig
    started = monotonic
    envelope(wrk(*ensure_args), operation: "ensure", status: 5, error: "busy")
    assert_operator monotonic - started, :>=, 9.5
    refute_path_exists @destination
    refute_equal 0, git_process(@repo, "show-ref", "--verify", "refs/heads/#{@branch}").status

    FileUtils.touch(release)
    command.result
    wait_until("Git did not complete once the blocked child was released") do
      completed.exist? && completed.read.include?("exit=")
    end
    assert completed.read.end_with?("exit=0\n"), completed.read
    preserved = context(@destination)
    assert_workspace(preserved, path: @destination, branch: @branch, kind: "linked", managed: false)
    conflict
    registered = register(@destination)
    assert_equal registered["workspace"], ensure_workspace("reused")["workspace"]
  end

  def test_a10_interrupt_after_git_success_preserves_unmanaged_checkout
    command, release, = git_boundary("after")
    assert_equal @branch, git(@destination, "branch", "--show-current")
    (@destination / "user-file").binwrite("operator data\n")
    command.kill
    assert_equal Signal.list.fetch("KILL"), command.wait.termsig
    FileUtils.touch(release)
    command.result

    refute_path_exists worktree_record(@destination)
    assert_workspace(context(@destination), path: @destination, branch: @branch, kind: "linked", managed: false)
    conflict
    registered = register(@destination)
    assert_equal "operator data\n", (@destination / "user-file").binread
    assert_equal registered["workspace"], ensure_workspace("reused")["workspace"]
  end

  def test_b1_verify_exact_assignment_without_writes
    created = ensure_workspace
    expected = assignment(created)
    child = @destination / "subdirectory"
    child.mkdir
    (@destination / "tracked").binwrite("dirty\n")
    (@destination / "untracked").binwrite("local\0data")
    record = worktree_record(@destination)
    protected_files = [@repo_record, record, record.dirname.dirname / "index",
                       @destination / "tracked", @destination / "untracked"]
    before = protected_files.map { |path| [path.binread, path.mtime] }
    sentinel = @home / "unexpected-command"
    %w[fzf tmux aoe bd dolt mise ssh ssh-add ssh-agent].each do |name|
      command = @bin / name
      command.write("#!/bin/sh\necho invoked >> \"$WRK_TEST_SENTINEL\"\nexit 99\n")
      command.chmod(0o755)
    end
    @env["WRK_TEST_SENTINEL"] = sentinel.to_s

    verify_conflict(expected, cwd: @root)
    matched = envelope(verify(expected, cwd: child, env: {
      "GIT_DIR" => (@other / ".git").to_s, "GIT_WORK_TREE" => @other.to_s,
      "GIT_COMMON_DIR" => (@other / ".git").to_s, "GIT_INDEX_FILE" => sentinel.to_s
    }), operation: "workspace.verify", result: "matched")
    assert_equal created["repository"], matched["repository"]
    assert_equal created["workspace"], matched["workspace"]
    {
      "path" => @other, "branch" => "some/other-branch",
      "repository_id" => SecureRandom.uuid, "workspace_id" => SecureRandom.uuid
    }.each do |field, value|
      assert_equal [field], verify_conflict(expected.merge(field => value)).dig("error", "mismatches")
    end
    assert_equal before, protected_files.map { |path| [path.binread, path.mtime] }
    refute_path_exists sentinel
  end

  def test_b1_verify_never_takes_a_preparation_lock_or_repairs_metadata
    expected = assignment(ensure_workspace)
    lock = @repo_record.dirname / "preparation.lock"
    lock.open("r") do |held|
      held.flock(File::LOCK_EX)
      envelope(verify(expected), operation: "workspace.verify", result: "matched")
    end
    lock.unlink
    record = worktree_record(@destination)
    record.binwrite("{malformed")
    verify_conflict(expected)
    assert_equal "{malformed", record.binread
    refute_path_exists lock

    # A Git execution error is distinct from a bad expectation or a mismatch.
    (@bin / "git").unlink
    (@bin / "git").write("#!/bin/sh\nexit 128\n")
    (@bin / "git").chmod(0o755)
    envelope(verify(expected), operation: "workspace.verify", status: 1, error: "failed")
    refute_path_exists lock
  end

  def test_b1_verify_rejects_changed_or_unmanaged_checkout
    created = ensure_workspace
    expected = assignment(created)
    alternate = @root / "alternate"
    ensure_workspace(path: alternate, branch: "codex/alternate")
    assert_equal %w[branch path workspace_id],
                 verify_conflict(expected, cwd: alternate).dig("error", "mismatches").sort
    clone = @root / "clone"
    git(@root, "clone", @repo, clone)
    verify_conflict(expected, cwd: clone)
    refute_path_exists clone / ".git" / "wrk"
    nested = @destination / "nested"
    git(@destination, "init", "--initial-branch=main", nested)
    verify_conflict(expected, cwd: nested)
    refute_path_exists nested / ".git" / "wrk"
    FileUtils.remove_entry(nested)

    git(@destination, "checkout", "--detach")
    verify_conflict(expected)
    git(@destination, "checkout", "-b", "codex/switched")
    verify_conflict(expected)
    git(@destination, "checkout", @branch)
    backlink = worktree_record(@destination).dirname.dirname / "gitdir"
    original_backlink = backlink.binread
    backlink.binwrite("/nonexistent/worktree/.git\n")
    verify_conflict(expected)
    assert_equal "/nonexistent/worktree/.git\n", backlink.binread
    backlink.binwrite(original_backlink)

    moved = @root / "moved"
    git(@repo, "worktree", "move", @destination, moved)
    assert_equal ["path"], verify_conflict(expected, cwd: moved).dig("error", "mismatches")
    git(@repo, "worktree", "remove", moved)
    ensure_workspace(base: nil)
    assert_equal ["workspace_id"], verify_conflict(expected).dig("error", "mismatches")
  end

  def test_b1_verify_requires_complete_unambiguous_arguments
    expected = assignment(ensure_workspace)
    args = verify_args(expected)
    invalid_grammar = [
      %w[workspace verify --json --path], args + ["--json"], args + ["--path", @destination],
      args + ["--repo", @destination], args + ["--cwd", @destination], args + ["extra"]
    ]
    expected.each_key { |field| invalid_grammar << verify_args(expected.reject { |key| key == field }) }
    invalid_grammar.each do |invalid|
      envelope(wrk(*invalid, cwd: @destination), operation: "workspace.verify", status: 2, error: "usage")
    end
    missing_json = wrk(*args.reject { |arg| arg == "--json" }, cwd: @destination)
    assert_equal 2, missing_json.status
    assert_empty missing_json.stdout
    { "path" => "relative", "branch" => "invalid branch", "repository_id" => "bad",
      "workspace_id" => "bad" }.each do |field, value|
      envelope(verify(expected.merge(field => value)), operation: "workspace.verify",
               status: 3, error: "invalid_input")
    end
  end

  def test_b1_guarded_registration_rechecks_native_checkout
    common = @repo / ".git"
    guards = ["--expect-common-dir", common, "--expect-branch", @branch]
    args = ["--register", "--repo", @destination, "--json"]
    @destination.dirname.mkpath
    git(@repo, "worktree", "add", "-b", @branch, @destination)
    initial = context(@destination)
    refute initial.dig("workspace", "managed")
    verify_conflict({"path" => @destination, "branch" => @branch,
                     "repository_id" => SecureRandom.uuid, "workspace_id" => SecureRandom.uuid})
    refute_path_exists @repo_record
    refute_path_exists worktree_record(@destination)
    git(@repo, "worktree", "remove", @destination)
    git(@other, "worktree", "add", "-b", @branch, @destination)
    envelope(wrk(*args, *guards), operation: "register", status: 4, error: "conflict")
    refute_path_exists @other / ".git" / "wrk" / "repository.json"
    refute_path_exists worktree_record(@destination)
    git(@other, "worktree", "remove", @destination)
    git(@repo, "worktree", "add", @destination, @branch)
    child = @destination / "child"
    child.mkdir
    envelope(wrk("--register", "--repo", child, "--json", *guards),
             operation: "register", status: 4, error: "conflict")

    [guards.take(2), guards.drop(2), ["--expect-repository-id", SecureRandom.uuid]].each do |incomplete|
      envelope(wrk(*args, *incomplete), operation: "register", status: 2, error: "usage")
    end
    git(@destination, "checkout", "-b", "codex/switched")
    envelope(wrk(*args, *guards), operation: "register", status: 4, error: "conflict")
    git(@destination, "checkout", @branch)
    envelope(wrk(*args, *guards, "--expect-repository-id", SecureRandom.uuid),
             operation: "register", status: 4, error: "conflict")
    refute_path_exists @repo_record
    refute_path_exists worktree_record(@destination)

    (@destination / "tracked").binwrite("dirty\n")
    (@destination / "untracked").binwrite("local\0data")
    record = worktree_record(@destination)
    files = [@destination / "tracked", @destination / "untracked", record.dirname.dirname / "index"]
    before = files.map(&:binread)
    registration = git(@repo, "worktree", "list", "--porcelain")
    registered = envelope(wrk(*args, *guards), operation: "register", result: "registered")
    rid = registered.dig("repository", "id")
    identity = [@repo_record, record].map { |path| [path.binread, path.mtime] }
    envelope(wrk(*args, *guards, "--expect-repository-id", SecureRandom.uuid),
             operation: "register", status: 4, error: "conflict")
    replay = envelope(wrk(*args, *guards, "--expect-repository-id", rid),
                      operation: "register", result: "already_registered")
    assert_equal registered["workspace"], replay["workspace"]
    assert_equal registered["repository"], replay["repository"]
    envelope(verify(assignment(registered)), operation: "workspace.verify", result: "matched")
    assert_equal registration, git(@repo, "worktree", "list", "--porcelain")
    assert_equal before, files.map(&:binread)
    assert_equal identity, [@repo_record, record].map { |path| [path.binread, path.mtime] }
  end

  private

  def assignment(context)
    workspace = context.fetch("workspace")
    { "path" => workspace.fetch("path"), "branch" => workspace.fetch("branch"),
      "repository_id" => context.fetch("repository").fetch("id"), "workspace_id" => workspace.fetch("id") }
  end

  def verify_args(expected)
    ["workspace", "verify", "--json", *expected.flat_map { |field, value| ["--#{field.tr('_', '-')}", value] }]
  end

  def verify(expected, cwd: @destination, **options)
    wrk(*verify_args(expected), cwd: cwd, **options)
  end

  def verify_conflict(expected, **options)
    envelope(verify(expected, **options), operation: "workspace.verify", status: 4, error: "conflict")
  end

  def find_command(name, path = ENV.fetch("PATH"))
    path.split(File::PATH_SEPARATOR).map { |dir| File.join(dir, name) }.find do |candidate|
      File.file?(candidate) && File.executable?(candidate)
    end
  end

  def start_command(*args, cwd: @root, env: {})
    command = Command.new(@env.merge(env), args, cwd: cwd)
    @commands << command
    command
  end

  def git_process(repo, *args)
    start_command(@git, "-C", repo, *args).result
  end

  def git(repo, *args)
    result = git_process(repo, *args)
    assert_equal 0, result.status, result.inspect
    result.stdout.strip
  end

  def init_repo(name, commit: true)
    repo = @root / name
    repo.mkdir
    git(repo, "init", "--initial-branch=main")
    if commit
      (repo / "tracked").binwrite("initial\n")
      git(repo, "add", "tracked")
      git(repo, "commit", "-m", "Initial commit")
    end
    repo
  end

  def worktree_record(worktree)
    Pathname.new(git(worktree, "rev-parse", "--absolute-git-dir")) / "wrk" / "workspace.json"
  end

  def ensure_args(repo: @repo, path: @destination, branch: @branch, base: "main")
    args = ["--ensure", "--repo", repo, "--branch", branch, "--path", path, "--json"]
    args.concat(["--base", base]) if base
    args
  end

  def start_wrk(*args, **options)
    start_command(WRK, *args, **options)
  end

  def wrk(*args, **options)
    start_wrk(*args, **options).result
  end

  def assert_optional_equal(expected, actual, detail = nil)
    if expected.nil?
      assert_nil actual, detail
    else
      assert_equal expected, actual, detail
    end
  end

  def envelope(process, operation:, result: nil, status: 0, error: nil)
    evidence = process.inspect
    assert_equal status, process.status, evidence
    assert process.stdout.end_with?("\n"), evidence
    assert_equal 1, process.stdout.lines.length, evidence
    payload = JSON.parse(process.stdout)
    assert_equal 1, payload.fetch("schema_version")
    assert_optional_equal operation, payload.fetch("operation")
    assert_equal status.zero?, payload.fetch("ok")
    assert_optional_equal result, payload.fetch("result")
    assert payload.key?("repository")
    assert payload.key?("workspace")
    if status.zero?
      assert_nil payload.fetch("error")
    else
      assert_nil payload["repository"]
      assert_nil payload["workspace"]
      failure = payload.fetch("error")
      assert_equal error, failure.fetch("code")
      refute_empty failure.fetch("message").strip
      path = failure.fetch("path")
      assert(path.nil? || path.is_a?(String))
    end
    payload
  end

  def ensure_workspace(result = "created", **options)
    envelope(wrk(*ensure_args(**options)), operation: "ensure", result: result)
  end

  def conflict(**options)
    envelope(wrk(*ensure_args(**options)), operation: "ensure", status: 4, error: "conflict")
  end

  def register(path, result = "registered")
    envelope(wrk("--register", "--repo", path, "--json"), operation: "register", result: result)
  end

  def context(path, explicit: false, env: {})
    process = if explicit
                wrk("--context", "--repo", path, "--json", cwd: @other, env: env)
              else
                wrk("--context", "--json", cwd: path, env: env)
              end
    envelope(process, operation: "context", result: "context")
  end

  def assert_workspace(payload, path:, branch:, kind:, managed:)
    workspace = payload.fetch("workspace")
    assert_equal path.to_s, workspace.fetch("path")
    assert_optional_equal branch, workspace.fetch("branch")
    assert_equal kind, workspace.fetch("kind")
    assert_equal managed, workspace.fetch("managed")
    if managed
      assert_match UUID, workspace.fetch("id")
    else
      assert_nil workspace.fetch("id")
    end
  end

  def monotonic
    Process.clock_gettime(Process::CLOCK_MONOTONIC)
  end

  def wait_until(message)
    deadline = monotonic + COMMAND_TIMEOUT
    until yield
      flunk message if monotonic >= deadline
      sleep 0.025
    end
  end

  def git_boundary(phase)
    marker = @root / "mutation-blocked"
    release = @root / "release-mutation"
    completed = @root / "mutation.log"
    shim = @bin / "git"
    shim.unlink
    shim.write(<<~RUBY_SHIM)
      #!#{RbConfig.ruby}
      git = #{@git.inspect}
      phase = ENV["WRK_TEST_GIT_PHASE"]
      unless phase && ARGV.each_cons(2).any? { |args| args == %w[worktree add] }
        exec(git, *ARGV, close_others: false)
      end

      if phase == "after"
        system(git, *ARGV, close_others: false)
        exit($?.exitstatus || 1) unless $?.success?
      end
      File.write(#{marker.to_s.inspect}, "")
      sleep 0.025 until File.exist?(#{release.to_s.inspect})
      if phase == "before"
        # Keep Git's progress available if its parent closes the pipes.
        status = File.open(#{completed.to_s.inspect}, "w") do |log|
          system(git, *ARGV, out: log, err: log, close_others: false)
          code = $?.exitstatus || 1
          log.puts("exit=#{'#{code}'}")
          code
        end
        exit(status)
      end
    RUBY_SHIM
    shim.chmod(0o755)
    command = start_wrk(*ensure_args, env: { "WRK_TEST_GIT_PHASE" => phase })
    wait_until("wrk did not reach the Git mutation boundary") do
      flunk "wrk exited before reaching Git mutation: #{command.result.inspect}" if command.finished?
      marker.exist?
    end
    [command, release, completed]
  end
end

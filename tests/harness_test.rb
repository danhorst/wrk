# frozen_string_literal: true

require "fileutils"
require "json"
require "minitest"
require "open3"
require "pathname"
require "tmpdir"

# Exercise the release-only protocol in disposable homes. Never consult a
# developer's installed wrk, CLI tools, host settings, graph or credentials.
class HarnessTest < Minitest::Test
  PROFILES = {"codex" => "CODEX_HOME", "claude" => "CLAUDE_CONFIG_DIR", "copilot" => "COPILOT_HOME"}.freeze

  def setup
    @home = Pathname(Dir.mktmpdir("wrk-profiles-")).realpath
    bin = @home / "bin"
    bin.mkdir
    %w[git fzf tmux aoe bd dolt codex claude copilot].each do |tool|
      path = bin / tool
      path.write("#!/bin/sh\necho unexpected >> \"$HOME/calls\"\nexit 98\n")
      path.chmod(0o700)
    end
    @env = {"HOME" => @home.to_s, "PATH" => bin.to_s, "BEADS_WORKSPACES" => "/absent",
            "WRK_BACKEND" => "aoe", "WRK_WORKTREE_ROOT" => (@home / "custom trees").to_s}
  end

  def teardown
    refute_path_exists @home / "calls"
  ensure
    FileUtils.remove_entry(@home)
  end

  def cli(*args, status: 0)
    out, err, result = Open3.capture3(@env, CANDIDATE, *args, unsetenv_others: true, chdir: @home.to_s)
    assert_equal status, result.exitstatus, "#{args.inspect}\n#{out}\n#{err}"
    out
  end

  def snapshot(dir)
    dir.glob("**/*", File::FNM_DOTMATCH).to_h do |path|
      info = path.lstat
      content = path.symlink? ? path.readlink : (path.binread if info.file?)
      [path, [info.ino, info.mode, info.mtime, content]]
    end
  end

  def test_dispatch_and_read_only_check
    %w[install check uninstall].each do |action|
      cli("harness", action, status: 2)
      cli("harness", action, "unsupported", status: 2)
      cli("harness", action, "codex", "--json", status: 2)
    end
    cli("harness", status: 2)
    assert_equal({}, JSON.parse(cli("--capabilities", "--json")).fetch("hook_adapters"))
    before = snapshot(@home)
    PROFILES.each_key do |host|
      report = cli("harness", "check", host, status: 1)
      assert_includes report, "Skill: missing"
      assert_includes report, "manual only"
      assert_includes report, "Reminder delivery: unverified"
      assert_includes report, "Stop diagnostic visibility: unverified"
      assert_includes report, "custom trees"
      cli("harness", "uninstall", host)
    end
    assert_equal before, snapshot(@home)
  end

  PROFILES.each do |host, variable|
    define_method("test_#{host}_profile_isolation_and_ownership") do
      default = @home / ".#{host}"
      custom = @home / "other #{host}"
      link = custom / "skills/wrk-workspaces"
      default_link = default / "skills/wrk-workspaces"
      cli("skill", "install", host)
      assert default_link.symlink?
      [default, custom].each do |dir|
        dir.mkpath
        (dir / "settings.json").write("{\"unrelated\":true}\n")
        (dir / "hooks.json").write("{ /* preserve verbatim */ }\n")
      end
      original = snapshot(default)
      @env[variable] = custom.to_s
      report = cli("harness", "install", host)
      assert_includes report, custom.to_s
      assert_includes report, "Skill: installed"
      assert_includes cli("harness", "check", host), "Editor dispatch and assignment recovery: unverified"
      assert link.symlink?
      assert_equal default_link.readlink, link.readlink
      installed = snapshot(custom)
      cli("harness", "install", host)
      cli("harness", "check", host)
      cli("skill", "check", host)
      assert_equal installed, snapshot(custom)
      2.times { cli("harness", "uninstall", host) }
      refute link.symlink?
      assert_equal "{ /* preserve verbatim */ }\n", (custom / "hooks.json").read
      assert_equal "{\"unrelated\":true}\n", (custom / "settings.json").read
      cli("skill", "install", host)
      cli("harness", "install", host)
      cli("harness", "uninstall", host)
      assert link.symlink?, "independent skill removed"
      cli("skill", "uninstall", host)
      refute link.symlink?
      assert_equal original, snapshot(default)
      cli("harness", "install", host)
      current = snapshot(custom)
      @env.delete(variable)
      cli("skill", "uninstall", host)
      refute default_link.symlink?
      assert_equal current, snapshot(custom)
    end
  end

  def test_unsafe_override_has_no_fallback
    (@home / "alias").make_symlink(@home)
    unsafe = @home / "writable"
    unsafe.mkdir
    unsafe.chmod(0o777)
    before = snapshot(@home)
    ["", "relative", "/", "#{@home}/alias/profile", unsafe.to_s].each do |path|
      @env["CODEX_HOME"] = path
      %w[harness skill].each do |group|
        %w[install check uninstall].each { |action| cli(group, action, "codex", status: 1) }
      end
    end
    assert_equal before, snapshot(@home)
  end

  def test_changed_receipt_cannot_authorize_removal
    cli("harness", "install", "copilot")
    receipt = @home / ".copilot/.wrk-workspaces/skill-link.json"
    assert_equal 0o600, receipt.stat.mode & 0o777
    receipt.write(receipt.read.sub("{", '{"target":"/other",'))
    before = snapshot(@home)
    %w[check uninstall install].each do |action|
      cli("harness", action, "copilot", status: 1)
      assert_equal before, snapshot(@home)
    end
  end

  def test_changed_link_is_preserved
    cli("harness", "install", "codex")
    link = @home / ".codex/skills/wrk-workspaces"
    link.unlink
    link.make_symlink(@home / "unrelated")
    before = snapshot(@home)
    %w[check install uninstall].each do |action|
      assert_includes cli("harness", action, "codex", status: 1), "Skill: changed"
      assert_equal before, snapshot(@home)
    end
  end
end

Dir.mktmpdir("wrk-candidate-") do |tmp|
  HarnessTest::CANDIDATE = File.join(tmp, "wrk candidate")
  system("go", "build", "-ldflags", "-X main.version=2.7.0", "-o", HarnessTest::CANDIDATE,
         "./cmd/wrk", chdir: File.expand_path("..", __dir__), exception: true)
  exit(Minitest.run(ARGV) ? 0 : 1)
end

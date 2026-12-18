# frozen_string_literal: true

# Opt-in B0 check with aoe 1.28+, tmux, fzf and tree. Keep all services local.
require "io/console"
require "json"
require "open3"
require "pty"
require "timeout"
require "tmpdir"

WRK = File.realpath(ENV.fetch("WRK_BIN", File.expand_path("../wrk", __dir__)))

def run(*args)
  out, err, result = Open3.capture3(*args)
  raise "#{args.first} failed: #{err}" unless result.success?
  out
end

def sessions
  JSON.parse(run("aoe", "list", "--json")).map do |row|
    row.values_at("id", "profile", "path", "title", "state")
  end.sort
end

def inspect_checkout(path)
  # Forward to the real CLI and record every aoe invocation made by wrk.
  Dir.mkdir("bin")
  File.write("bin/aoe", <<~'SH')
    #!/bin/sh
    echo "$*" >> "$HOME/aoe.calls"
    PATH="$ORIGINAL_PATH" exec aoe "$@"
  SH
  File.write("bin/mise", "#!/bin/sh\ntouch \"$HOME/mise.called\"\nexit 1\n")
  File.chmod(0o700, "bin/aoe", "bin/mise")
  env = {"PATH" => "#{Dir.pwd}/bin:#{ENV.fetch('PATH')}", "ORIGINAL_PATH" => ENV.fetch("PATH")}
  PTY.spawn(env, WRK, "native") do |reader, keyboard, pid|
    reader.winsize = [45, 180]
    expect = lambda do |text|
      buffer = +"".b
      Timeout.timeout(15) do
        buffer << reader.readpartial(8192) until buffer.include?(text)
      end
    rescue Timeout::Error, EOFError, Errno::EIO
      raise "terminal did not show #{text.inspect}"
    end
    expect.call("uniquePreview")
    keyboard.write("\x14")
    expect.call("Session name:")
    %w[worker live trash].each do |name|
      keyboard.write("#{name}\r")
      expect.call("already in use")
    end
    keyboard.write("fresh\r")
    expect.call("[fresh]")
    cwd = run("tmux", "display-message", "-p", "-t", "=fresh:", '#{pane_current_path}')
    raise "wrong inspection cwd" unless cwd == path + "\n"
    calls = File.readlines("aoe.calls", chomp: true)
    raise "unexpected aoe action" unless calls.all? { |args| ["list --json", "session list-trash"].include?(args) }
    raise "mise invoked" if File.exist?("mise.called")
    yield
    keyboard.write("\x02d")
    Timeout.timeout(5) do
      # Drain tmux's final screen updates so a full PTY cannot block exit.
      begin
        reader.read
      rescue Errno::EIO
        # A closed PTY returns EIO instead of EOF on some systems.
      end
      _, status = Process.wait2(pid)
      raise "inspection failed" unless status.success?
    end
  end
end

Dir.mktmpdir("wrk-b0-", "/tmp") do |tmp|
  root = File.realpath(tmp)
  ENV.replace("HOME" => root, "TMPDIR" => root, "TMUX_TMPDIR" => root,
              "PATH" => ENV.fetch("PATH"), "SHELL" => "/bin/sh", "TERM" => "xterm-256color",
              "LANG" => "en_US.UTF-8", "GIT_CONFIG_NOSYSTEM" => "1", "AOE_NO_AUTOSTART" => "1",
              "WRK_BACKEND" => "aoe", "WRK_PROJECT_ROOT" => "#{root}/git")
  %w[CONFIG_HOME CACHE_HOME DATA_HOME STATE_HOME RUNTIME_DIR].each { |key| ENV["XDG_#{key}"] = root }
  Dir.chdir(root)
  repo = "#{root}/git/org/project"
  path = "#{root}/space \tand\nnewline/repo"
  run("git", "init", "-b", "main", repo)
  run("git", "-C", repo, "-c", "user.name=Test", "-c", "user.email=test@example.invalid",
      "commit", "--allow-empty", "-m", "seed")
  run("git", "-C", repo, "worktree", "add", "-b", "native", path)
  run("git", "-C", repo, "worktree", "add", "--detach", "#{root}/other/repo")
  File.write("#{path}/uniquePreview", "dirty")
  File.write("#{repo}/.env", "SECRET=fixture")
  Dir.mkdir("agent-of-empires")
  File.write("agent-of-empires/config.toml", <<~TOML)
    environment = ["SSH_AUTH_SOCK"]
    [session]
    custom_agents = { shell = "sh" }
  TOML

  puts run("aoe", "--version")
  run("tmux", "-f", "/dev/null", "new-session", "-d", "-s", "worker", "-c", repo, "sleep 90")
  begin
    daemon = spawn("aoe", "serve", "--core-only", "--foreground", out: "daemon.log", err: [:child, :out])
    Timeout.timeout(15) do
      loop do
        status, _, result = Open3.capture3("aoe", "serve", "--status")
        if result.success?
          raise "unexpected daemon" unless status.include?("PID #{daemon})") && status.include?(root)
          break
        end
        sleep 0.2
      end
    end
    run("aoe", "profile", "create", "wrk-b0")
    ENV["AGENT_OF_EMPIRES_PROFILE"] = "wrk-b0"
    run("aoe", "add", path, "-t", "repo-trash", "--tool", "shell")
    run("aoe", "remove", "repo-trash")
    run("aoe", "add", path, "-t", "repo-live", "--tool", "shell", "--launch")
    before = sessions
    expected = [["repo-live", "live"], ["repo-trash", "trashed"]]
    raise "wrong fixture" unless before.map { |row| row.last(2) }.sort == expected &&
                                 before.all? { |row| row[1..2] == ["wrk-b0", path] }
    live_id = before.find { |row| row.last == "live" }.first
    live = "aoe_repo-live_#{live_id[0, 8]}"
    client = IO.popen(["tmux", "-C", "attach-session", "-t", "=#{live}"], "r+")
    clients = -> { run("tmux", "list-clients", "-F", '#{client_session}').lines.map(&:chomp).sort }
    Timeout.timeout(5) { sleep 0.05 until clients.call == [live] }
    pane = -> { run("tmux", "display-message", "-p", "-t", "=#{live}:", '#{pane_id} #{pane_pid}') }
    original = pane.call
    inspect_checkout(path) do
      raise "worker interrupted" unless clients.call == [live, "fresh"] && pane.call == original
      raise "aoe records changed" unless sessions == before
      raise "checkout changed" unless File.read("#{path}/uniquePreview") == "dirty" &&
                                      !File.exist?("#{path}/.env") && !File.exist?("#{repo}/.git/wrk")
    end
    raise "worker lost after detach" unless clients.call == [live] && pane.call == original
    puts "PASS Ctrl-T rejected tmux, live and trashed aoe collisions, preserved the attached worker and opened the exact checkout"
  ensure
    if daemon
      begin
        Process.kill("TERM", daemon)
      rescue Errno::ESRCH
        # The foreground daemon already exited.
      end
      Process.wait(daemon)
    end
    system("tmux", "kill-server")
    client&.close
  end
end

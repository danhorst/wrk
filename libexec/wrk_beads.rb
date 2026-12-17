# frozen_string_literal: true

require 'cgi'
require 'fileutils'
require 'json'
require 'open3'

module WrkBeads
  HELP = %w[help -h --help].freeze
  VERSION = %w[version -V --version].freeze
  ROUTING_FLAGS = %w[--global --repo --db --database --directory].freeze
  DEFAULT_ROOT = '~/.local/share/beads/workspaces'

  def self.usage
    puts <<~USAGE
      Usage: wrk beads GRAPH --actor ACTOR BD_COMMAND [ARGS...]
             wrk beads GRAPH --actor ACTOR --resolve-store
             wrk beads --help | --version
      Example: wrk beads synthetic --actor session-a ready --json
      Stores: ${BEADS_WORKSPACES:-~/.local/share/beads/workspaces}/GRAPH
    USAGE
  end

  def self.fail_command(message)
    abort "wrk beads: #{message}"
  end

  def self.validate_actor(actor)
    actor = actor.dup.force_encoding(Encoding::UTF_8)
    fail_command('--actor must be valid UTF-8') unless actor.valid_encoding?
    return if (1..255).cover?(actor.bytesize) && !actor.match?(/\p{Cc}/)

    fail_command('--actor must contain 1–255 UTF-8 bytes and no control characters')
  end

  def self.validate_options(args, actor)
    comments = %w[comments comment].include?(args.first)
    args.each_with_index do |arg, index|
      flag, separator, value = arg.partition('=')
      short = arg.b.match?(/\A-[^-]/n) ? arg.b.sub(/\A-[hVqv]*/n, '') : ''
      fail_command('supply --actor once, immediately after the graph') if flag == '--actor'
      if ROUTING_FLAGS.include?(flag) || short.sub(/\Af*/n, '').start_with?('C')
        fail_command('select a graph by name; database/directory overrides are unsupported')
      end

      if comments && short.start_with?('a')
        flag = '--author'
        value = short.delete_prefix('a')
        separator = value.empty? ? '' : '='
        value = value.delete_prefix('=').force_encoding(arg.encoding)
      end
      next unless flag == '--author'

      value = args[index + 1] if separator.empty?
      fail_command('--author must match --actor') unless value == actor
    end
  end

  # Init can create missing ancestors. Resolve every ancestor that exists so
  # init and preflight agree when the user configures a symlinked root.
  def self.canonical_root(path)
    File.realpath(path)
  rescue Errno::ENOENT
    File.expand_path(File.basename(path), canonical_root(File.dirname(path)))
  end

  def self.workspaces_root
    path = ENV.fetch('BEADS_WORKSPACES', DEFAULT_ROOT)
    path = File.expand_path(path) if path.start_with?('~')
    fail_command('BEADS_WORKSPACES must be absolute') unless File.absolute_path?(path)
    canonical_root(path)
  rescue SystemCallError, ArgumentError
    fail_command('cannot resolve BEADS_WORKSPACES')
  end

  def self.within?(path, directory)
    path == directory || path.start_with?(directory.end_with?('/') ? directory : "#{directory}/")
  end

  def self.resolve_store(root, name)
    path = File.join(root, name)
    workspace = File.realpath(path)
    store = File.realpath(File.join(workspace, '.beads'))
    metadata = File.realpath(File.join(store, 'metadata.json'))
    unless within?(workspace, root) && within?(store, root) && within?(metadata, store)
      fail_command("graph escapes its configured store: #{path}")
    end
    unless File.directory?(workspace) && File.directory?(store) && File.file?(metadata)
      fail_command("graph missing or incomplete: #{path}")
    end
    [workspace, store]
  rescue SystemCallError
    fail_command("graph missing or incomplete: #{path}; use 'wrk beads #{name} --actor ACTOR init' for a new store")
  end

  def self.homebrew_tools(env)
    prefix, status = Open3.capture2(env, 'brew', '--prefix', unsetenv_others: true)
    fail_command('cannot locate Homebrew') unless status.success? && File.absolute_path?(prefix.strip)

    bd = File.join(prefix.strip, 'opt/beads/bin/bd')
    dolt_bin = File.join(prefix.strip, 'opt/dolt/bin')
    unless File.executable?(bd) && File.file?(bd) && File.executable?(File.join(dolt_bin, 'dolt')) &&
           File.file?(File.join(dolt_bin, 'dolt'))
      fail_command("install the Homebrew tools with 'brew install beads dolt'")
    end
    env['PATH'] = [dolt_bin, File.dirname(bd), env['PATH']].compact.join(File::PATH_SEPARATOR)
    bd
  rescue SystemCallError
    fail_command('cannot locate Homebrew')
  end

  def self.init_workspace(root, name, env)
    workspace = File.join(root, name)
    FileUtils.mkdir_p(root)
    Dir.mkdir(workspace)
    # A store may sit below a dotfiles checkout. Give it its own Git context.
    pid = Process.spawn(env, 'git', 'init', '--quiet', workspace, unsetenv_others: true)
    _, status = Process.wait2(pid)
    exit(status.exitstatus || 128 + status.termsig) unless status.success?

    [workspace, File.join(workspace, '.beads')]
  rescue Errno::EEXIST
    fail_command("#{workspace} exists; inspect it instead of reinitializing")
  end

  def self.mermaid(jsonl)
    titles = {}
    edges = []
    jsonl.each_line do |line|
      next if line.strip.empty?

      issue = JSON.parse(line)
      id = issue.fetch('id')
      titles[id] = "#{issue.fetch('title')} (#{issue.fetch('status')})"
      issue.fetch('dependencies', []).each do |dependency|
        target = dependency.fetch('depends_on_id')
        titles[target] ||= target
        edges << [target, id, dependency.fetch('type')]
      end
    end

    nodes = titles.keys.sort.each_with_index.to_h { |key, index| [key, "n#{index}"] }
    puts 'flowchart TD'
    nodes.each do |key, node|
      title = CGI.escapeHTML("#{key}: #{titles.fetch(key)}").tr("\n", ' ')
      puts %(  #{node}["#{title}"])
    end
    edges.sort.each do |source, target, kind|
      label = CGI.escapeHTML(kind)
      arrow = kind == 'blocks' ? "-->|#{label}|" : "-. #{label} .->"
      puts "  #{nodes.fetch(source)} #{arrow} #{nodes.fetch(target)}"
    end
  end

  def self.run(argv)
    if argv.empty? || (argv.length == 1 && HELP.include?(argv.first))
      usage
      return argv.empty? ? 64 : 0
    end

    # Ignore routing and actors inherited from the caller's repository or shell.
    env = ENV.to_h.reject { |key, _| key.start_with?('BEADS_', 'BD_', 'GIT_') }
    env.merge!('DO_NOT_TRACK' => '1', 'BD_DOLT_AUTO_COMMIT' => 'on')
    if argv.length == 1 && VERSION.include?(argv.first)
      exec(env, homebrew_tools(env), '--version', unsetenv_others: true)
    end

    name, *args = argv
    unless name.b.match?(/\A[a-z][a-z0-9-]*\z/n)
      fail_command('graph names must start with a lowercase letter; use a-z, 0-9, -')
    end
    if args.length == 1 && (HELP.include?(args.first) || VERSION.include?(args.first))
      exec(env, homebrew_tools(env), *args, unsetenv_others: true)
    end

    flag, actor, command, *rest = args
    if flag != '--actor' || actor.nil? || actor.start_with?('-') || command.nil? ||
       (command.start_with?('-') && command != '--resolve-store')
      fail_command('supply --actor ACTOR after the graph, followed by a command')
    end

    args = [command, *rest]
    validate_actor(actor)
    validate_options(args, actor)
    if args.include?('--resolve-store') && args != ['--resolve-store']
      fail_command('--resolve-store takes no extra arguments')
    end
    root = workspaces_root
    if command == '--resolve-store'
      _, store = resolve_store(root, name)
      puts store
      return 0
    end

    File.umask(0o077)
    if command == 'init'
      fail_command('init takes no extra arguments') unless rest.empty?
      bd = homebrew_tools(env)
      workspace, store = init_workspace(root, name, env)
      args = ['init', '--server', '--prefix', name, '--skip-hooks', '--skip-agents', '--non-interactive']
    else
      workspace, store = resolve_store(root, name)
      bd = homebrew_tools(env)
    end

    env.merge!('BEADS_DIR' => store, 'BEADS_ACTOR' => actor)
    options = { chdir: workspace, unsetenv_others: true }
    bd_command = [bd, '--sandbox', '--dolt-auto-commit=on', "--actor=#{actor}"]
    exec(env, *bd_command, *args, **options) unless args == ['mermaid']

    output, status = Open3.capture2(env, *bd_command, 'export', **options)
    mermaid(output) if status.success?
    status.exitstatus || 128 + status.termsig
  rescue SystemCallError => e
    fail_command(e.message)
  end
end

exit WrkBeads.run(ARGV)

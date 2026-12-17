# frozen_string_literal: true

require "digest"
require "fileutils"
require "json"
require "open3"
require "securerandom"
require "tempfile"

module WrkWorkspaces
  extend self

  SCHEMA_VERSION = 1
  LOCK_WAIT_SECONDS = 10
  OPERATIONS = {
    "ensure" => [%w[--repo --branch --path], %w[--base]],
    "context" => [[], %w[--repo]],
    "register" => [%w[--repo], []],
    "capabilities" => [[], []]
  }.freeze
  EXIT_STATUS = { "failed" => 1, "usage" => 2, "invalid_input" => 3, "conflict" => 4, "busy" => 5 }.freeze
  GIT_ENV = ENV.to_h.reject { |key, _| key.start_with?("GIT_") }.merge(
    "LC_ALL" => "C",
    "GIT_LFS_SKIP_SMUDGE" => "1",
    "GIT_NO_LAZY_FETCH" => "1",
    "GIT_OPTIONAL_LOCKS" => "0",
    "GIT_TERMINAL_PROMPT" => "0"
  ).freeze
  GIT = %w[
    git -c core.hooksPath=/dev/null -c core.fsmonitor=false -c maintenance.auto=false
    -c gc.auto=0 -c worktree.guessRemote=false -c core.warnAmbiguousRefs=true
  ].freeze
  SAFE_READ = File::RDONLY | File::NOFOLLOW | File::NONBLOCK
  UUID = /\A[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}\z/

  class WorkspaceError < StandardError
    attr_reader :code, :path

    def initialize(code, message, path = nil)
      super(message)
      @code = code
      @path = path
    end
  end

  class UniqueObject < Hash
    def []=(key, value)
      raise JSON::ParserError, "Duplicate JSON field" if key?(key)

      super
    end
  end

  Checkout = Data.define(:root, :common, :admin, :branch, :head, :location) do
    def kind
      admin == common ? "main" : "linked"
    end
  end
  Registration = Data.define(:path, :branch, :head, :locked, :prunable)
  GitResult = Data.define(:stdout, :stderr, :status) do
    def success?
      status.zero?
    end
  end

  def utf8(value)
    value.dup.force_encoding(Encoding::UTF_8)
  end

  def git(path, *args, lock: nil)
    options = { unsetenv_others: true, close_others: true, binmode: true }
    # An explicit fd mapping keeps the same open file description in Git.
    options[lock.fileno] = lock if lock
    stdout, stderr, status = Open3.capture3(GIT_ENV, *GIT, "-C", path, *args, **options)
    GitResult.new(utf8(stdout), stderr, status.exitstatus || 1)
  rescue SystemCallError, IOError
    raise WorkspaceError.new("failed", "Could not run Git. Check the Git installation.", path)
  end

  def git_value(path, *args)
    result = git(path, *args)
    unless result.success?
      raise WorkspaceError.new("failed", "Git #{args.first} failed. Inspect the repository.", path)
    end

    result.stdout.delete_suffix("\n")
  end

  def entry(path)
    File.lstat(path)
  rescue Errno::ENOENT
    nil
  rescue SystemCallError
    raise WorkspaceError.new("failed", "Could not inspect this path. Check permissions.", path)
  end

  def physical_directory(path)
    raise WorkspaceError.new("invalid_input", "An existing directory is required.", path) if path.empty?

    physical = utf8(File.realdirpath(path))
    return physical if File.directory?(physical)

    raise WorkspaceError.new("invalid_input", "An existing directory is required.", path)
  rescue Errno::ENOENT, Errno::ENOTDIR, Errno::ELOOP
    raise WorkspaceError.new("invalid_input", "An existing directory is required.", path)
  rescue SystemCallError
    raise WorkspaceError.new("failed", "Could not resolve the directory. Check permissions.", path)
  end

  def parents(path)
    result = []
    until (parent = File.dirname(path)) == path
      result << parent
      path = parent
    end
    result
  end

  def file_identity(info)
    [info.dev, info.ino]
  end

  def read_pointer(path)
    info = entry(path)
    unless info&.file?
      raise WorkspaceError.new("conflict", "Missing or invalid Git administration pointer.", path)
    end

    File.open(path, SAFE_READ) do |stream|
      unless file_identity(info) == file_identity(stream.stat)
        raise WorkspaceError.new("conflict", "The Git administration pointer changed during inspection.", path)
      end

      utf8(stream.binmode.read.sub(/[\r\n]+\z/, ""))
    end
  rescue SystemCallError, IOError
    raise WorkspaceError.new("failed", "Could not read the Git administration pointer.", path)
  end

  def discover(directory)
    begin
      Dir.open(directory, &:close)
    rescue SystemCallError
      raise WorkspaceError.new("failed", "Could not read the directory. Check permissions.", directory)
    end
    ancestry = [directory, *parents(directory)]
    found = git(directory, "rev-parse", "--absolute-git-dir")
    unless found.success?
      if found.stderr.include?("not a git repository") &&
         ancestry.none? { |parent| entry(File.join(parent, ".git")) }
        return nil
      end

      raise WorkspaceError.new("failed", "Git discovery failed. Inspect the .git marker and repository access.", directory)
    end

    worktree, bare, shallow = git_value(
      directory, "rev-parse", "--is-inside-work-tree", "--is-bare-repository", "--is-shallow-repository"
    ).lines(chomp: true)
    if worktree != "true" || bare == "true" || shallow == "true"
      raise WorkspaceError.new("invalid_input", "A full, nonbare Git worktree is required.", directory)
    end
    partial = git(directory, "config", "--get", "extensions.partialClone")
    promisor = git(directory, "config", "--type=bool", "--get-regexp", '^remote\..*\.promisor$')
    unless [0, 1].include?(partial.status) && [0, 1].include?(promisor.status)
      raise WorkspaceError.new("failed", "Could not inspect Git repository configuration.", directory)
    end
    if partial.success? || promisor.stdout.lines(chomp: true).any? { |line| line.end_with?(" true") }
      raise WorkspaceError.new("invalid_input", "Partial Git repositories are unsupported.", directory)
    end

    root = physical_directory(git_value(directory, "rev-parse", "--show-toplevel"))
    admin = physical_directory(found.stdout.delete_suffix("\n"))
    common = physical_directory(git_value(directory, "rev-parse", "--path-format=absolute", "--git-common-dir"))
    unless ancestry.include?(root)
      raise WorkspaceError.new("conflict", "Git returned a worktree root outside the requested directory's ancestry.", directory)
    end
    ancestry.take_while { |parent| parent != root }.each do |parent|
      marker = File.join(parent, ".git")
      if entry(marker)
        raise WorkspaceError.new("conflict", "Git discovery passed over an invalid nested .git marker.", marker)
      end
    end
    marker_path = File.join(root, ".git")
    marker = entry(marker_path)
    unless marker && (marker.file? || marker.directory?)
      raise WorkspaceError.new("conflict", "The worktree has an invalid .git marker.", marker_path)
    end
    if admin != common
      validate_backlink(admin, common, marker_path, marker)
    end

    symbolic = git(root, "symbolic-ref", "--quiet", "HEAD")
    unless [0, 1].include?(symbolic.status)
      raise WorkspaceError.new("failed", "Could not read the worktree HEAD.", root)
    end
    head = git(root, "rev-parse", "--verify", "--quiet", "HEAD^{commit}")
    unless [0, 1].include?(head.status)
      raise WorkspaceError.new("failed", "Could not resolve the worktree HEAD.", root)
    end
    ref = symbolic.stdout.delete_suffix("\n")
    branch = ref.delete_prefix("refs/heads/") if ref.start_with?("refs/heads/")
    unless head.success?
      local_ref = git(root, "show-ref", "--verify", "--quiet", ref)
      unless branch && local_ref.status == 1 && local_ref.stderr.empty?
        raise WorkspaceError.new("conflict", "Git HEAD does not resolve to an available commit.", root)
      end
    end

    location = [root, admin, common].map { |path| file_identity(File.stat(path)) }
    Checkout.new(root, common, admin, branch, head.success? ? head.stdout.strip : nil, location)
  end

  def validate_backlink(admin, common, marker_path, marker)
    unless File.dirname(admin) == File.join(common, "worktrees") && marker.file?
      raise WorkspaceError.new("conflict", "The linked worktree administration path is inconsistent.", admin)
    end

    pointer = read_pointer(File.join(admin, "gitdir"))
    edge = pointer.start_with?("/") ? pointer : File.join(admin, pointer)
    begin
      backlink = utf8(File.realdirpath(edge))
    rescue SystemCallError
      raise WorkspaceError.new("conflict", "The linked worktree backlink is broken.", edge)
    end
    unless entry(backlink)
      raise WorkspaceError.new("conflict", "The linked worktree backlink is broken.", edge)
    end
    unless backlink == marker_path
      raise WorkspaceError.new("conflict", "The linked worktree backlink points elsewhere.", edge)
    end
  end

  def require_checkout(path)
    discover(physical_directory(path)) ||
      raise(WorkspaceError.new("invalid_input", "An existing Git worktree is required.", path))
  end

  # Worktree listings can contain stale paths. Follow existing ancestors while
  # retaining the missing suffix so that a stale registration can still conflict.
  def registration_path(path)
    utf8(File.realdirpath(path))
  rescue Errno::ENOENT, Errno::ENOTDIR
    parent = File.dirname(path)
    if File.symlink?(path)
      target = File.readlink(path)
      return registration_path(target.start_with?("/") ? target : File.join(parent, target))
    end

    utf8(File.absolute_path(File.basename(path), registration_path(parent)))
  rescue Errno::ELOOP
    raise WorkspaceError.new("conflict", "A Git worktree registration has a symbolic link loop.", path)
  end

  def registrations(checkout)
    listing = git(checkout.root, "worktree", "list", "--porcelain", "-z")
    unless listing.success?
      raise WorkspaceError.new("failed", "Could not read Git worktree registrations.", checkout.root)
    end
    listing.stdout.split("\0\0").filter_map do |block|
      next if block.empty?

      fields = block.split("\0").to_h { |field| field.partition(" ").values_at(0, 2) }
      if !fields.key?("worktree") || fields.key?("bare")
        raise WorkspaceError.new("conflict", "The Git worktree registrations are inconsistent.", checkout.root)
      end
      branch = fields["branch"]
      if branch && !branch.start_with?("refs/heads/")
        raise WorkspaceError.new("conflict", "A Git worktree has an invalid branch reference.", checkout.root)
      end
      path = fields.fetch("worktree")
      unless path.start_with?("/")
        raise WorkspaceError.new("conflict", "A Git worktree registration has a relative path.", path)
      end
      head = fields["HEAD"]
      head = nil if head&.match?(/\A0*\z/)
      Registration.new(
        registration_path(path), branch&.delete_prefix("refs/heads/"),
        head, fields.key?("locked"), fields.key?("prunable")
      )
    end
  end

  def git_alias(value)
    return value.b.downcase unless value.valid_encoding?

    value.unicode_normalize(:nfc).downcase(:fold).unicode_normalize(:nfc)
  end

  def matching_registration(checkout, records)
    matches = records.select { |record| git_alias(record.path) == git_alias(checkout.root) }
    if matches.one?
      match = matches.first
      if match.path == checkout.root && match.branch == checkout.branch &&
         match.head == checkout.head && !match.prunable
        return match
      end
    end
    raise WorkspaceError.new("conflict", "Git registration disagrees with the actual checkout. Inspect Git worktree list.", checkout.root)
  end

  def metadata_directory(admin)
    directory = File.join(admin, "wrk")
    info = entry(directory)
    if info && !info.directory?
      raise WorkspaceError.new("conflict", "The wrk metadata directory is invalid.", directory)
    end
    directory
  end

  def read_record(path, *identity_keys)
    begin
      info = entry(path)
    rescue WorkspaceError
      raise WorkspaceError.new("conflict", "Could not inspect the wrk identity record.", path)
    end
    return nil unless info
    unless info.file?
      raise WorkspaceError.new("conflict", "The wrk identity record is not a regular file.", path)
    end

    data = File.open(path, SAFE_READ) do |stream|
      unless file_identity(info) == file_identity(stream.stat)
        raise WorkspaceError.new("conflict", "The wrk identity record changed during inspection.", path)
      end

      content = utf8(stream.binmode.read)
      raise JSON::ParserError, "Invalid encoding" unless content.valid_encoding?

      JSON.parse(content, object_class: UniqueObject)
    end
    version = data["schema_version"] if data.is_a?(Hash)
    unless version.is_a?(Integer) && version == SCHEMA_VERSION &&
           identity_keys.all? { |key| data[key].is_a?(String) && UUID.match?(data[key]) }
      raise WorkspaceError.new("conflict", "The wrk identity record has an unsupported schema or invalid ID.", path)
    end
    data
  rescue JSON::ParserError
    raise WorkspaceError.new("conflict", "The wrk identity record is malformed.", path)
  rescue SystemCallError, IOError
    raise WorkspaceError.new("conflict", "Could not read the wrk identity record.", path)
  end

  def identities(checkout)
    repository_path = File.join(metadata_directory(checkout.common), "repository.json")
    workspace_path = File.join(metadata_directory(checkout.admin), "workspace.json")
    repository = read_record(repository_path, "repository_id")
    workspace = read_record(workspace_path, "repository_id", "workspace_id")
    repository_id = repository&.fetch("repository_id")
    if workspace && workspace.fetch("repository_id") != repository_id
      raise WorkspaceError.new("conflict", "The workspace identity has no matching repository identity.", workspace_path)
    end

    [repository_id, workspace&.fetch("workspace_id")]
  end

  def create_metadata_directory(admin)
    directory = metadata_directory(admin)
    begin
      Dir.mkdir(directory, 0o700) unless entry(directory)
    rescue Errno::EEXIST
      # Another preparation may have created the directory before locking.
    end
    metadata_directory(admin)
  end

  def preparation_lock(checkout)
    path = File.join(create_metadata_directory(checkout.common), "preparation.lock")
    begin
      lock = File.open(path, File::CREAT | SAFE_READ, 0o600)
    rescue SystemCallError => error
      code = error.is_a?(Errno::ELOOP) ? "conflict" : "failed"
      raise WorkspaceError.new(code, "Could not open the repository preparation lock.", path)
    end
    opened = lock.stat
    unless opened.file?
      raise WorkspaceError.new("conflict", "The repository preparation lock is invalid.", path)
    end

    deadline = Process.clock_gettime(Process::CLOCK_MONOTONIC) + LOCK_WAIT_SECONDS
    until lock.flock(File::LOCK_EX | File::LOCK_NB)
      remaining = deadline - Process.clock_gettime(Process::CLOCK_MONOTONIC)
      if remaining <= 0
        raise WorkspaceError.new("busy", "Repository preparation is busy. Retry after the active operation finishes.", path)
      end
      sleep [remaining, 0.05].min
    end
    current = entry(path)
    unless current && file_identity(opened) == file_identity(current)
      raise WorkspaceError.new("conflict", "The repository preparation lock changed during acquisition.", path)
    end

    yield lock
  ensure
    # Closing leaves the lock held by a Git child that survives this process.
    lock&.close
  end

  def write_record(path, **fields)
    directory = File.dirname(path)
    Tempfile.create(".record-", directory) do |stream|
      stream.puts(JSON.generate({ schema_version: SCHEMA_VERSION, **fields }))
      stream.flush
      stream.fsync
      # A hard link publishes atomically and refuses to replace an existing file.
      File.link(stream.path, path)
    end
    File.open(directory, File::RDONLY, &:fsync)
  rescue Errno::EEXIST
    raise WorkspaceError.new("conflict", "A wrk identity record appeared during publication. Inspect the checkout.", path)
  rescue SystemCallError, IOError
    raise WorkspaceError.new("failed", "Could not persist wrk identity. Inspect Git registration and metadata before retrying.", path)
  end

  def assign_identity(checkout, repository_id)
    unless repository_id
      repository_id = SecureRandom.uuid
      write_record(File.join(create_metadata_directory(checkout.common), "repository.json"), repository_id: repository_id)
    end
    workspace_id = SecureRandom.uuid
    write_record(
      File.join(create_metadata_directory(checkout.admin), "workspace.json"),
      repository_id: repository_id, workspace_id: workspace_id
    )
    [repository_id, workspace_id]
  end

  def destination(value)
    unless value.start_with?("/")
      raise WorkspaceError.new("invalid_input", "The worktree destination must be an absolute path.", value)
    end

    current = "/"
    parts = value.split("/").reject { |part| part.empty? || part == "." }
    parts.each_with_index do |part, index|
      if part == ".."
        current = File.dirname(current)
        next
      end

      child = File.join(current, part)
      if entry(current)
        begin
          aliased = Dir.each_child(current, encoding: Encoding::UTF_8).any? do |name|
            name != part && git_alias(name) == git_alias(part)
          end
        rescue Errno::ENOTDIR
          raise WorkspaceError.new("conflict", "A destination ancestor is not a directory.", current)
        end
        if aliased
          raise WorkspaceError.new("conflict", "A case or Unicode alias already exists at the destination.", child)
        end
      end
      if entry(child)&.symlink?
        if index == parts.length - 1
          raise WorkspaceError.new("conflict", "The worktree destination is a symbolic link.", child)
        end

        begin
          target = utf8(File.realdirpath(child))
        rescue SystemCallError
          raise WorkspaceError.new("conflict", "A destination ancestor has an invalid symbolic link.", child)
        end
        unless entry(target)
          raise WorkspaceError.new("conflict", "A destination ancestor has an invalid symbolic link.", child)
        end
        child = target
      end
      current = child
    end
    current
  end

  def validate_new_destination(path, checkout, records)
    forbidden = [checkout.common, checkout.admin, *records.map(&:path)].map { |value| git_alias(value) }
    ancestors = parents(path)
    if [path, *ancestors].any? { |parent| forbidden.include?(git_alias(parent)) }
      raise WorkspaceError.new("conflict", "The destination lies in a Git worktree or administration directory.", path)
    end
    if path.split("/").any? { |part| git_alias(part) == ".git" }
      raise WorkspaceError.new("conflict", "The destination lies in Git administration data.", path)
    end
    ancestor = ancestors.find { |parent| entry(parent) }
    begin
      containing = discover(ancestor)
    rescue WorkspaceError => error
      raise unless error.code == "invalid_input"

      raise WorkspaceError.new("conflict", "A destination ancestor lies in a Git worktree or administration directory.", ancestor)
    end
    if containing
      raise WorkspaceError.new("conflict", "The destination is nested inside an existing Git worktree.", path)
    end
  end

  def validate_branch(checkout, branch, records)
    if branch.empty? || branch.start_with?("-") || branch.include?("@{-")
      raise WorkspaceError.new("invalid_input", "Specify an exact local branch name.", checkout.root)
    end
    branch_check = git(checkout.root, "check-ref-format", "--branch", branch)
    unless branch_check.success? && branch_check.stdout.delete_suffix("\n") == branch
      raise WorkspaceError.new("invalid_input", "Specify a valid, exact local branch name.", checkout.root)
    end

    refs = git_value(checkout.root, "for-each-ref", "--format=%(refname)", "refs/heads")
    branches = refs.lines(chomp: true).map { |ref| ref.delete_prefix("refs/heads/") }
    occupied = records.filter_map(&:branch)
    requested_parts = branch.split("/")
    ((branches | occupied) - [branch]).each do |other|
      difference = requested_parts.zip(other.split("/")).find { |left, right| left != right }
      unless difference&.last
        raise WorkspaceError.new("conflict", "The local branch namespace conflicts with the requested name.", checkout.root)
      end
      if git_alias(difference.first) == git_alias(difference.last)
        raise WorkspaceError.new("conflict", "A local branch has a case or Unicode alias of the requested name.", checkout.root)
      end
    end
    branches.include?(branch)
  end

  def commit_oid(checkout, ref, exact: false)
    if ref.empty? || ref.include?("@{-")
      raise WorkspaceError.new("invalid_input", "Specify a locally resolvable commit as the creation base.", checkout.root)
    end

    result = git(checkout.root, "rev-parse", "--verify", "--end-of-options", ref + "^{commit}")
    if !result.success? || (!exact && result.stderr.include?("is ambiguous"))
      raise WorkspaceError.new("invalid_input", "Could not resolve a local commit. Inspect the requested ref and local objects.", checkout.root)
    end
    result.stdout.strip
  end

  def stable_checkout(original)
    current = require_checkout(original.root)
    unless [current.common, current.admin, current.location] == [original.common, original.admin, original.location]
      raise WorkspaceError.new("conflict", "The worktree changed during preparation. Inspect Git registration.", original.root)
    end

    current
  end

  def reusable_checkout(path, branch, source, records, repository_id)
    unless File.directory?(path)
      raise WorkspaceError.new("conflict", "The destination already exists.", path)
    end
    checkout = require_checkout(path)
    unless checkout.root == path && checkout.common == source.common && checkout.branch == branch && checkout.head
      raise WorkspaceError.new("conflict", "The existing destination is not the requested attached worktree.", path)
    end
    matching_registration(checkout, records)
    if records.any? { |record| record.branch == branch && record.path != path }
      raise WorkspaceError.new("conflict", "The branch is also checked out elsewhere. Inspect Git worktree list.", path)
    end
    ids = identities(checkout)
    if ids.first != repository_id || ids.last.nil?
      raise WorkspaceError.new("conflict", "The existing worktree is unmanaged. Inspect it before explicit registration.", path)
    end

    ["reused", checkout, ids]
  rescue WorkspaceError => error
    raise unless error.code == "invalid_input"

    raise WorkspaceError.new("conflict", "The existing destination is not the requested attached worktree.", path)
  end

  def ensure_workspace(args)
    source = require_checkout(args.fetch("--repo"))
    preparation_lock(source) do |lock|
      source = stable_checkout(source)
      records = registrations(source)
      matching_registration(source, records)
      unless source.branch && source.head
        raise WorkspaceError.new("invalid_input", "Ensure requires an attached source branch with a commit.", source.root)
      end

      repository_id, = identities(source)
      branch = args.fetch("--branch")
      branch_exists = validate_branch(source, branch, records)
      raw_path = args.fetch("--path")
      path = destination(raw_path)
      return reusable_checkout(path, branch, source, records, repository_id) if entry(path)

      validate_new_destination(path, source, records)
      if records.any? { |record| record.branch == branch }
        raise WorkspaceError.new("conflict", "The requested branch is checked out elsewhere. Inspect Git worktree list.", path)
      end
      base = args["--base"]
      if branch_exists
        if base
          raise WorkspaceError.new("conflict", "A creation base cannot be supplied for an existing free branch.", path)
        end
        oid = commit_oid(source, "refs/heads/" + branch, exact: true)
        add_options = []
        ref = branch
      else
        unless base
          raise WorkspaceError.new("invalid_input", "A locally resolvable --base is required for a new branch.", path)
        end
        oid = commit_oid(source, base)
        add_options = ["--no-track", "-b", branch]
        ref = oid
      end

      FileUtils.mkdir_p(File.dirname(path))
      if destination(raw_path) != path || entry(path)
        raise WorkspaceError.new("conflict", "The destination changed during preparation. Inspect the path.", path)
      end
      added = git(source.root, "worktree", "add", *add_options, "--", path, ref, lock: lock)
      unless added.success?
        code = added.stderr.include?("already") ? "conflict" : "failed"
        raise WorkspaceError.new(code, "Git worktree creation failed. Inspect Git worktree list, the branch, and the destination.", path)
      end

      checkout = require_checkout(path)
      unless checkout.root == path && checkout.common == source.common && checkout.kind == "linked" &&
             checkout.branch == branch && checkout.head == oid
        raise WorkspaceError.new("conflict", "The new checkout disagrees with the request. Inspect the preserved Git worktree.", path)
      end
      matching_registration(checkout, registrations(stable_checkout(source)))
      unless identities(checkout) == [repository_id, nil]
        raise WorkspaceError.new("conflict", "Identity changed during creation. Inspect the new worktree and its metadata.", path)
      end

      ["created", checkout, assign_identity(checkout, repository_id)]
    end
  end

  def register(args)
    path = physical_directory(args.fetch("--repo"))
    checkout = require_checkout(path)
    unless checkout.root == path
      raise WorkspaceError.new("invalid_input", "Registration requires the exact worktree root.", path)
    end

    preparation_lock(checkout) do
      checkout = stable_checkout(checkout)
      record = matching_registration(checkout, registrations(checkout))
      ids = identities(checkout)
      return ["already_registered", checkout, ids] if ids.last

      if record.locked || entry(File.join(checkout.admin, "locked"))
        raise WorkspaceError.new("conflict", "The unmanaged Git worktree is locked. Inspect the lock before registration.", path)
      end

      ["registered", checkout, assign_identity(checkout, ids.first)]
    end
  end

  def context(args)
    path = physical_directory(args.fetch("--repo") { Dir.pwd })
    checkout = discover(path)
    return ["not_in_repository", nil, [nil, nil]] unless checkout

    matching_registration(checkout, registrations(checkout))
    ["context", checkout, identities(checkout)]
  end

  def cleanup_candidate(source_path, candidate_path)
    source = require_checkout(source_path)
    candidate = require_checkout(candidate_path)
    unless candidate.root == utf8(File.absolute_path(candidate_path)) && candidate.kind == "linked" &&
           source.kind == "main" && source.root == physical_directory(source_path) &&
           candidate.common == source.common && candidate.branch && candidate.head
      raise WorkspaceError.new("conflict", "The cleanup target is not a linked branch of the selected source.", candidate_path)
    end
    records = registrations(source)
    matching_registration(source, records)
    registration = matching_registration(candidate, records)
    if records.any? { |record| record.branch == candidate.branch && record.path != candidate.root }
      raise WorkspaceError.new("conflict", "The cleanup branch is also checked out in another worktree.", candidate_path)
    end
    identities(source)
    ids = identities(candidate)
    if ids.last || registration.locked || entry(File.join(candidate.admin, "locked"))
      raise WorkspaceError.new("conflict", "The cleanup target is managed or locked.", candidate_path)
    end

    # Inodes bind a selection to the checkout, and HEAD detects intervening commits.
    marker = File.stat(File.join(candidate.root, ".git"))
    evidence = [source.root, source.common, source.location, candidate.root, candidate.admin, candidate.location, *file_identity(marker)]
    token = Digest::SHA256.hexdigest(Marshal.dump([evidence, candidate.branch, candidate.head, ids]))
    [source, candidate, token]
  end

  def cleanup(arguments)
    operation, *args = arguments
    if operation == "cleanup-check" && args.length == 2
      _, candidate, token = cleanup_candidate(*args)
      puts "#{candidate.branch}\t#{token}"
      return
    end
    unless operation == "cleanup-remove" && args.length == 4
      raise WorkspaceError.new("usage", "Invalid cleanup helper arguments.")
    end

    source_path, candidate_path, branch, token = args
    source = require_checkout(source_path)
    preparation_lock(source) do |lock|
      current_source, candidate, current_token = cleanup_candidate(source_path, candidate_path)
      unless source.common == current_source.common && source.location == current_source.location &&
             candidate.branch == branch && current_token == token
        raise WorkspaceError.new("conflict", "The cleanup target changed after selection.", candidate_path)
      end

      removed = git(source.root, "worktree", "remove", "--", candidate.root, lock: lock)
      unless removed.success?
        raise WorkspaceError.new("failed", "Git refused normal worktree removal. Inspect the preserved checkout.", candidate.root)
      end

      begin
        deleted_branch = git(source.root, "branch", "-d", "--", branch, lock: lock).success?
      rescue WorkspaceError
        deleted_branch = false
      end
      warn "Note: branch #{branch.inspect} not deleted. Inspect its merge state." unless deleted_branch
    end
  end

  def parse_options(arguments, operation)
    flag = "--#{operation}"
    unless operation && arguments.count("--json") == 1 && arguments.count(flag) == 1
      raise WorkspaceError.new("usage", "Select exactly one headless operation and supply --json.")
    end

    required, optional = OPERATIONS.fetch(operation)
    allowed = required | optional
    values = {}
    remaining = arguments.dup
    until remaining.empty?
      arg = remaining.shift
      next if arg == flag || arg == "--json"

      unless allowed.include?(arg) && !values.key?(arg)
        raise WorkspaceError.new("usage", "Unknown, duplicate, or inappropriate headless option.")
      end
      value = remaining.shift
      if value.nil? || value.start_with?("--")
        raise WorkspaceError.new("usage", "#{arg} requires a value.")
      end
      values[arg] = value
    end
    unless (required - values.keys).empty?
      raise WorkspaceError.new("usage", "A required headless option is missing.")
    end

    values
  end

  def respond(operation, result = nil, checkout = nil, ids = [nil, nil], error: nil)
    payload = {
      schema_version: SCHEMA_VERSION,
      operation: operation,
      ok: error.nil?,
      result: result,
      repository: nil,
      workspace: nil,
      error: nil
    }
    if error
      payload[:error] = { code: error.code, message: error.message, path: error.path&.scrub }
    end
    if checkout
      repository_id, workspace_id = ids
      payload[:repository] = { id: repository_id, common_git_dir: checkout.common.scrub }
      payload[:workspace] = {
        id: workspace_id, path: checkout.root.scrub, kind: checkout.kind,
        branch: checkout.branch&.scrub, managed: !workspace_id.nil?
      }
      payload[:workspace][:branch] = nil unless checkout.head
    end
    if result == "capabilities"
      payload.merge!(operations: %w[ensure context register], runtime_setup: false)
    end

    puts JSON.generate(payload)
  end

  def main(arguments)
    arguments = arguments.map { |arg| utf8(arg) }
    selected = arguments.filter_map { |arg| arg.delete_prefix("--") if arg.start_with?("--") } & OPERATIONS.keys
    operation = selected.first if selected.one?
    json_output = arguments.include?("--json")
    cleaning = %w[cleanup-check cleanup-remove].include?(arguments.first) && selected.empty? && !json_output
    begin
      if cleaning
        cleanup(arguments)
      else
        args = parse_options(arguments, operation)
        case operation
        when "capabilities" then respond(operation, "capabilities")
        when "ensure" then respond(operation, *ensure_workspace(args))
        when "context" then respond(operation, *context(args))
        when "register" then respond(operation, *register(args))
        end
      end
      return 0
    rescue WorkspaceError => error
      failure = error
    rescue SystemCallError, IOError
      failure = WorkspaceError.new("failed", "Could not access the filesystem. Inspect permissions and any preserved Git state.")
    end

    respond(operation, error: failure) if json_output
    path = " (#{failure.path})" if failure.path && !failure.path.empty?
    warn "wrk: #{failure.message}#{path}"
    EXIT_STATUS.fetch(failure.code)
  end
end

exit WrkWorkspaces.main(ARGV) if $PROGRAM_NAME == __FILE__

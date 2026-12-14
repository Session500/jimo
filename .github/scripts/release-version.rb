require "yaml"
require "rubygems"

config = YAML.safe_load(File.read("apps/desktop/nsgo.yaml"))
version = config.fetch("version").to_s
puts "appcast=#{!config.dig("updates", "key").to_s.strip.empty?}"
stable = /\A(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)\z/
abort "Expected a stable desktop version, got #{version.inspect}" unless stable.match?(version)

tags = IO.popen(["git", "tag", "--list", "v*"], &:readlines)
abort "Cannot read release tags" unless $?.success?
latest = tags.map { |tag| tag.chomp.delete_prefix("v") }
             .select { |tag| stable.match?(tag) }
             .map { |tag| Gem::Version.new(tag) }.max
publish = ENV.fetch("GITHUB_EVENT_NAME") != "pull_request" && (!latest || Gem::Version.new(version) > latest)
warn "Desktop #{version}, latest stable tag #{latest || 'none'}, publish=#{publish}"
puts "version=#{version}"
puts "publish=#{publish}"

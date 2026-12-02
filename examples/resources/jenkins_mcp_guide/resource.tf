# Override the instructions the MCP server sends to clients. Destroying the
# resource brings back the instructions that ship with the plugin.
resource "jenkins_mcp_guide" "instructions" {
  name    = "instructions"
  content = <<-EOT
    Use this Jenkins through its MCP tools. Read the release-process guide
    before you change a release job.
  EOT
}

# Add a guide that clients list and read on demand.
resource "jenkins_mcp_guide" "release" {
  name        = "release-process"
  title       = "Release process"
  description = "How to cut and publish a release from Jenkins"
  order       = 60
  content     = <<-EOT
    # Release process

    1. Tag the release commit.
    2. Run the release job with the tag.
  EOT
}

# For full specification on the configuration of this file visit:
# https://github.com/hashicorp/integration-template#metadata-configuration
integration {
  name = "Pethost"
  description = "The Pethost plugin deploys Docker images that Packer built and pushed to projects on Pethost."
  identifier = "packer/pethost-dev/pethost"
  docs {
    process_docs = true
    readme_location = "./README.md"
    external_url = "https://github.com/pethost-dev/packer-plugin-pethost"
  }
  license {
    type = "MPL-2.0"
    url = "https://github.com/pethost-dev/packer-plugin-pethost/blob/main/LICENSE"
  }
  component {
    type = "post-processor"
    name = "Pethost"
    slug = "pethost"
  }
}

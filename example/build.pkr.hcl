# A page served by nginx, built with the docker builder, pushed to Docker Hub and deployed to the
# Pethost project "hello":
#
#   export PETHOST_TOKEN=pth_...
#   packer init .
#   packer build -var docker_username=you -var docker_password=... .

packer {
  required_plugins {
    docker = {
      source  = "github.com/hashicorp/docker"
      version = ">= 1.1.0"
    }
    pethost = {
      source  = "github.com/pethost-dev/pethost"
      version = ">= 0.1.0"
    }
  }
}

variable "docker_username" {
  type = string
}

variable "docker_password" {
  type      = string
  sensitive = true
}

source "docker" "hello" {
  image  = "nginx:1.27-alpine"
  commit = true
  changes = [
    "ENTRYPOINT [\"/docker-entrypoint.sh\"]",
    "CMD [\"nginx\", \"-g\", \"daemon off;\"]",
  ]
}

build {
  sources = ["source.docker.hello"]

  provisioner "shell" {
    inline = ["echo '<h1>Built by Packer</h1>' > /usr/share/nginx/html/index.html"]
  }

  post-processors {
    post-processor "docker-tag" {
      repository = "${var.docker_username}/hello"
      tags       = ["latest"]
    }

    post-processor "docker-push" {
      login          = true
      login_username = var.docker_username
      login_password = var.docker_password
    }

    post-processor "pethost" {
      project = "hello"
    }
  }
}

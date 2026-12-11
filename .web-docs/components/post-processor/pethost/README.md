Type: `pethost`
Artifact BuilderId: `packer.post-processor.pethost`

The `pethost` post-processor deploys an image to a project on [Pethost](https://pethost.dev/).
Put it after
[`docker-push`](https://developer.hashicorp.com/packer/integrations/hashicorp/docker/latest/components/post-processor/docker-push),
in the same `post-processors` block:
it writes a compose.yaml whose one service runs the image that was pushed, pinned by the digest
`docker-push` read, sends it to the project's machine and waits while Pethost pulls the image and
starts it. The first build creates the project, and each later build deploys a new version of it.
Packer's output shows the deploy's log as it runs, then the project's HTTPS address, if it has
one. A build that finds the project busy, as with a deploy from the panel, waits for its turn.

Between builds the project keeps what was set on Pethost: its `.env`, where its settings and
secrets go, and its name, routes and visitor password. The service reads the `.env`, so set those
values in the Pethost panel rather than in the template.

Pethost pulls the image itself, so it must be one anyone can pull: a public repository on Docker
Hub, GitHub Container Registry or another registry.

For a project with more than one service, or with volumes, give its whole compose.yaml in
`compose`. Pethost runs it as written, or refuses it with what to change, and deploys nothing.
Each port it publishes that answers HTTP gets an HTTPS address. A project that publishes no port
gets an address only from its first deploy that succeeds, and only if exactly one port listens
in it and answers HTTP. An `x-pethost` block in `compose` is read only by the build that creates
the project: later builds keep the project's name, routes and password. In HCL a `${` is
interpolation, so write Compose's own as `$${`, for example `$${DATABASE_URL:?}`. An image named
by a tag is pulled only when the machine lacks it, so give each build a tag of its own, such as
its version.

## Configuration Reference

### Required

<!-- Code generated from the comments of the Config struct in post-processor/pethost/config.go; DO NOT EDIT MANUALLY -->

- `project` (string) - The id of the Pethost project to deploy, such as `hello`. The first build creates the
  project and later builds deploy new versions of it.

<!-- End of code generated from the comments of the Config struct in post-processor/pethost/config.go; -->


### Optional

<!-- Code generated from the comments of the Config struct in post-processor/pethost/config.go; DO NOT EDIT MANUALLY -->

- `token` (string) - An API token of your Pethost account, `pth_...`, which you make in the panel's Settings,
  under API tokens. Defaults to the environment variable `PETHOST_TOKEN`.

- `workspace` (string) - The workspace to deploy to, by its id or its name. Defaults to the environment variable
  `PETHOST_WORKSPACE`. Without either, the account's only workspace is used.

- `image` (string) - The image the project runs, such as `ghcr.io/you/hello:1.0`. Defaults to the input
  artifact's image: the one `docker-push` pushed, pinned by the digest it read. Pethost
  pulls it, so anyone must be able to pull it. Not with `compose`.

- `service` (string) - The name of the service that runs the image in the compose.yaml the post-processor writes.
  Defaults to `app`.

- `compose` (string) - A whole compose.yaml to deploy in place of the one the post-processor writes, for a project
  with more than one service or a volume, for example
  `templatefile("compose.yaml.pkrtpl", { image = local.image })`. It is taken as written. An
  `x-pethost` block in it is read only by the build that creates the project: later builds
  keep the project's. Not with `image`.

- `api_url` (string) - The address of the Pethost API. Defaults to the environment variable `PETHOST_URL`, and
  else to `https://console.pethost.dev`.

<!-- End of code generated from the comments of the Config struct in post-processor/pethost/config.go; -->


## Example Usage

A page served by nginx, built with the `docker` builder, pushed to Docker Hub and deployed to the
project `hello`. The API token comes from the environment variable `PETHOST_TOKEN`.

```hcl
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
```

A project of two services, whose compose.yaml is written in the template. Pethost serves the
project's address from the port `web` publishes, since it answers HTTP:

```hcl
post-processor "pethost" {
  project = "shop"
  compose = <<-EOT
    services:
      web:
        image: you/shop:${var.version}
        ports: ["8080:80"]
        env_file: [{path: .env, required: false}]
        environment:
          REDIS_URL: redis://cache:6379
      cache:
        image: valkey/valkey:8-alpine
        volumes: [cache:/data]
    volumes:
      cache: {}
  EOT
}
```

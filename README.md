# Packer Plugin for Pethost

The Pethost plugin for [Packer](https://developer.hashicorp.com/packer) deploys the images you
build to [Pethost](https://pethost.dev/), hosting for Docker Compose projects. Its `pethost`
post-processor comes after Packer's `docker-tag` and `docker-push`, in one `post-processors`
block: it makes the image that was
pushed the new version of a project on Pethost, pinned by its digest, follows the deploy's log in
Packer's output, and ends with the project's HTTPS address, if it has one. The first build creates
the project.

Its documentation is on the Packer integrations portal, and in [docs/](docs/).

## Installation

```hcl
packer {
  required_plugins {
    pethost = {
      source  = "github.com/pethost-dev/pethost"
      version = ">= 0.1.0"
    }
  }
}
```

Then run `packer init`, or install it with `packer plugins install github.com/pethost-dev/pethost`.

## Usage

```hcl
post-processors {
  post-processor "docker-tag" {
    repository = "you/hello"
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
```

The post-processor reads an API token of your Pethost account from `PETHOST_TOKEN`: make one in
the [panel](https://console.pethost.dev), in Settings under "API tokens". Pethost pulls the image
itself, so it must be one anyone can pull. [example/](example/) is a whole template, and
[the post-processor's page](.web-docs/components/post-processor/pethost/README.md) lists every option, among them
`compose`, a whole compose.yaml for a project of several services.

## Building it

With Go (the version in `.go-version`):

```sh
go build -o packer-plugin-pethost
packer plugins install --path packer-plugin-pethost github.com/pethost-dev/pethost
```

`make test` runs the tests, `make plugin-check` checks the plugin against the Packer plugin SDK,
and `make generate` renders the docs from `docs/` and the configuration's comments into
`.web-docs/`, which the integrations portal reads. A tag `v<version>` releases it (GoReleaser,
`.github/workflows/release.yml`), its checksums signed by the key in [KEYS](KEYS).

## License

[MPL-2.0](LICENSE)

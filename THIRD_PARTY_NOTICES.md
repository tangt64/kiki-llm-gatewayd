# Third-party notices

The Go runtime and standard library license accompanies the binary archives in LICENSE-Go.txt. Source builds use the license in GOROOT/LICENSE.

The local launcher downloads the official [llama.cpp b9400 release](https://github.com/ggml-org/llama.cpp/releases/tag/b9400) separately. See its [license](https://github.com/ggml-org/llama.cpp/blob/b9400/LICENSE) and the notices shipped with the upstream distribution. These pins identify the exact archives used for the local candidate.

| File | SHA-256 |
|---|---|
| llama-b9400-bin-win-vulkan-x64.zip | c526bbecba85916f21b31e0dd6d7e98d4f0d4823b8fad8bc3b348a5aee8afb77 |
| llama-b9400-bin-ubuntu-x64.tar.gz | 48a6e10175d3152ee76dc8c7a9c591a72700addc8b833c118621227909541a89 |

No model weights or llama.cpp executables are included in the native archives. Model licenses, GPU drivers and container base images have separate terms. Review those terms before redistribution.


[HashiCorp yamux v0.1.2](https://github.com/hashicorp/yamux/tree/v0.1.2) is used unmodified under the [Mozilla Public License 2.0](https://github.com/hashicorp/yamux/blob/v0.1.2/LICENSE). Copyright (c) 2014 HashiCorp, Inc.

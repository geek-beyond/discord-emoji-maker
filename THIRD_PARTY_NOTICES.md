# Third-party notices

- `internal/renderer/assets/NotoSansJP-Bold.otf` is Noto Sans CJK JP Bold, distributed by the Noto CJK project under the SIL Open Font License 1.1. See `internal/renderer/assets/OFL.txt` and https://github.com/notofonts/noto-cjk.
- `build/wasm_exec.js` is the Go runtime support file, distributed under the BSD 3-Clause license. The license text is included below; the generated runtime retains its source header.
- Go dependencies retain their upstream licenses; their versions and checksums are recorded in `go.mod` and `go.sum`. Wrangler and Node.js are managed by `mise.toml` and retain their upstream licenses.
- The UI preview embeds `@skyra/discord-components-core` (MIT), bundled with esbuild. Its license is stored in `internal/renderer/assets/discord-components-LICENSE.txt`. The generated HTML also includes the installed dependencies' license texts and the bundle's license comments. These preview dependencies are separate from the Worker application.

## Go runtime license

```text
Copyright 2009 The Go Authors.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are
met:

   * Redistributions of source code must retain the above copyright
notice, this list of conditions and the following disclaimer.
   * Redistributions in binary form must reproduce the above
copyright notice, this list of conditions and the following disclaimer
in the documentation and/or other materials provided with the
distribution.
   * Neither the name of Google LLC nor the names of its
contributors may be used to endorse or promote products derived from
this software without specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS
"AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT
LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR
A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT
OWNER OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL,
SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT
LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE,
DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY
THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
(INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
```

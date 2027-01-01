# Third-party notices

## Scope

The [Apache License 2.0](LICENSE) applies to original Weld code.
Third-party components retain their own licenses and notices.

The source tree includes the Font Awesome font, two [test fonts](ui/testdata/font/README.md),
the Catppuccin themes and compiled shader assets. It does not bundle the Go
toolchain, application executables or native SDL libraries. `go.mod` and
`go.sum` identify Go dependencies. Weld does not vendor the Go modules.

Keep the accompanying licenses and notices when redistributing these assets.
For binary distributions, check the components in the actual build.

## Catppuccin palette

The optional Latte and Mocha themes use [Catppuccin Palette v1.8.0](https://github.com/catppuccin/palette/blob/07d02aa110ef9eb7e7427afca5c73ba9cf7f8ebd/palette.json).
Copyright © 2021 Catppuccin. The source tree and local Linux bundle include
the [MIT license](themes/catppuccin/LICENSE) with the theme files.

## Fonts

- **Font Awesome Free Solid 6.7.2** (`internal/icons/fa-solid-900.ttf`):
  SIL Open Font License 1.1. The existing [Font Awesome notice and OFL
  text](internal/icons/LICENSE.txt) identifies Fonticons, Inc. and the Reserved
  Font Name “Font Awesome”. The font and notice are both declared as embeds in
  `internal/icons/icons.go`. Keep the file in the source snapshot and ship it as
  a readable file with each binary distribution containing the font; do not
  depend on the embedding alone. The font remains under the OFL and may not be
  sold by itself. The notice also describes terms for other upstream formats;
  the bundled asset is the TTF.
- **Go Regular, Go Mono, Go Bold, and Go Italic** (`golang.org/x/image` v0.49.0):
  Enamel uses all four faces. The demo uses Go Regular and Go Mono.
  The SDL renderer uses Go Regular as the default. The
  source snapshot references these packages rather than vendoring the fonts.
  Include the following notice with binaries or other distributions that
  contain the fonts. It is reproduced verbatim from the pinned module's
  `font/gofont/ttfs/README`.

```text
These fonts were created by the Bigelow & Holmes foundry specifically for the
Go project. See https://blog.golang.org/go-fonts for details.

They are licensed under the same open source license as the rest of the Go
project's software:

Copyright (c) 2016 Bigelow & Holmes Inc.. All rights reserved.

Distribution of this font is governed by the following license. If you do not
agree to this license, including the disclaimer, do not distribute or modify
this font.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are met:

	* Redistributions of source code must retain the above copyright notice,
	  this list of conditions and the following disclaimer.

	* Redistributions in binary form must reproduce the above copyright notice,
	  this list of conditions and the following disclaimer in the documentation
	  and/or other materials provided with the distribution.

	* Neither the name of Google Inc. nor the names of its contributors may be
	  used to endorse or promote products derived from this software without
	  specific prior written permission.

DISCLAIMER: THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS
"AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO,
THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE
ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT OWNER OR CONTRIBUTORS BE LIABLE
FOR ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL
DAMAGES (INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR
SERVICES; LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER
CAUSED AND ON ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY,
OR TORT (INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
```

## Linux amd64 binary dependencies

The local Prism, Demo, OneWindow, and SplitBill executables contain the
following components. Check each built executable again if the Go toolchain,
module versions, or build options change; a module or test appearing in the dependency
graph is not proof its code is in a particular executable.

| Component | Local license evidence and distribution notes |
| --- | --- |
| Go runtime and standard library | The local Go 1.27.5 package's BSD-3-Clause `LICENSE` and notices for linked `memmove` and Cephes-derived trigonometry are below. OneWindow and SplitBill also link the toolchain's vendored `golang.org/x/net/dns/dnsmessage`; that vendor directory's `LICENSE` and `PATENTS` match the Go BSD and patent texts below. This is separate from the `x/net` module pin in `go.mod`. |
| `github.com/clipperhouse/uax29/v2` `v2.7.0` | Module `LICENSE`: MIT. The `graphemes` package also incorporates generated tables derived from Unicode 17.0.0 data. Both notices are reproduced below. |
| `github.com/jupiterrider/purego-sdl3` `v0.0.0-20260514083405-8523da70a041` | Module `LICENSE`: Unlicense, reproduced below. This is the Go binding, not the native SDL libraries. |
| `github.com/ebitengine/purego` `v0.8.3` | Module `LICENSE`: Apache-2.0; include a copy (the root `LICENSE` supplies the standard text). Keep applicable file-level attributions, including notices for the Go runtime-derived code under BSD-3-Clause identified in the module's `README.md`. The Go BSD text below also covers that code. |
| `golang.org/x/sys` `v0.51.0` | All four applications use `x/sys/unix`. The module’s `LICENSE` and `PATENTS` match the `x/image` texts below. |
| `golang.org/x/text` `v0.45.0` | The font parser uses the encoding packages. The module `LICENSE` and `PATENTS` match the `x/image` texts below. |
| `golang.org/x/image` `v0.49.0` | Module `LICENSE` matches the Go BSD-3-Clause text below; module `PATENTS` is reproduced below. The Bigelow & Holmes font notice above is separate. |
| `github.com/tdewolff/parse/v2` `v2.25.0` | All four binaries; see the CSS lexer notice below. |
| `github.com/godbus/dbus/v5` `v5.2.4` | OneWindow and SplitBill only; see the Linux D-Bus notice below. SplitBill opts in to accessibility, while OneWindow links the library without opting in. |

Ship the applicable license and notice texts with the executable, including
this file, the Apache-2.0 text and the referenced Font Awesome notice where the
font is included. This inventory is not a clearance for other build targets,
static linking, or installer bundles.

### Go BSD-3-Clause license

Verbatim from the local Go package's `LICENSE` and the matching `x/image` `LICENSE`.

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

### Go linux/amd64 `runtime.memmove` attribution

The linked implementation derives from Inferno's `libkern/memmove-386.s`.
The following notice appears in Go 1.27.5's `src/runtime/memmove_amd64.s`:

```text
Copyright © 1994-1999 Lucent Technologies Inc. All rights reserved.
Revisions Copyright © 2000-2007 Vita Nuova Holdings Limited (www.vitanuova.com).  All rights reserved.
Portions Copyright 2009 The Go Authors. All rights reserved.

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in
all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT.  IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN
THE SOFTWARE.
```

### Go `math` trigonometry attribution

Go 1.27.5's `src/math/sin.go` identifies `sin` and `cos` as derived from the
Cephes Math Library Release 2.8 (June 2000):

> Copyright 1984, 1987, 1989, 1992, 2000 by Stephen L. Moshier

### Go additional patent grant

Verbatim from `golang.org/x/image` v0.49.0, `PATENTS`; the local toolchain
vendors the same text at `src/vendor/golang.org/x/net/PATENTS`.

```text
Additional IP Rights Grant (Patents)

"This implementation" means the copyrightable works distributed by
Google as part of the Go project.

Google hereby grants to You a perpetual, worldwide, non-exclusive,
no-charge, royalty-free, irrevocable (except as stated in this section)
patent license to make, have made, use, offer to sell, sell, import,
transfer and otherwise run, modify and propagate the contents of this
implementation of Go, where such license applies only to those patent
claims, both currently owned or controlled by Google and acquired in
the future, licensable by Google that are necessarily infringed by this
implementation of Go.  This grant does not include claims that would be
infringed only as a consequence of further modification of this
implementation.  If you or your agent or exclusive licensee institute or
order or agree to the institution of patent litigation against any
entity (including a cross-claim or counterclaim in a lawsuit) alleging
that this implementation of Go or any code incorporated within this
implementation of Go constitutes direct or contributory patent
infringement, or inducement of patent infringement, then any patent
rights granted to you under this License for this implementation of Go
shall terminate as of the date such litigation is filed.
```

### purego-sdl3 license

Verbatim from the pinned module's `LICENSE`.

```text
This is free and unencumbered software released into the public domain.

Anyone is free to copy, modify, publish, use, compile, sell, or
distribute this software, either in source code form or as a compiled
binary, for any purpose, commercial or non-commercial, and by any
means.

In jurisdictions that recognize copyright laws, the author or authors
of this software dedicate any and all copyright interest in the
software to the public domain. We make this dedication for the benefit
of the public at large and to the detriment of our heirs and
successors. We intend this dedication to be an overt act of
relinquishment in perpetuity of all present and future rights to this
software under copyright law.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND,
EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF
MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT.
IN NO EVENT SHALL THE AUTHORS BE LIABLE FOR ANY CLAIM, DAMAGES OR
OTHER LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE,
ARISING FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR
OTHER DEALINGS IN THE SOFTWARE.

For more information, please refer to <https://unlicense.org>
```

### uax29 license

Verbatim from the pinned module's [`LICENSE`](https://github.com/clipperhouse/uax29/blob/v2.7.0/LICENSE).

```text
MIT License

Copyright (c) 2020 Matt Sherman

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

### Unicode 17.0.0 data notice

The generated grapheme tables incorporate data from the [Unicode Character
Database 17.0.0](https://www.unicode.org/Public/17.0.0/ucd/). The release's
[notice](https://www.unicode.org/Public/17.0.0/ucd/ReadMe.txt) states:

> © 2025 Unicode®, Inc.
> Unicode and the Unicode Logo are registered trademarks of Unicode, Inc. in
> the U.S. and other countries.
> For terms of use and license, see https://www.unicode.org/terms_of_use.html

The applicable license text is reproduced from [Unicode License V3](https://www.unicode.org/license.txt).

```text
UNICODE LICENSE V3

COPYRIGHT AND PERMISSION NOTICE

Copyright © 1991-2026 Unicode, Inc.

NOTICE TO USER: Carefully read the following legal agreement. BY
DOWNLOADING, INSTALLING, COPYING OR OTHERWISE USING DATA FILES, AND/OR
SOFTWARE, YOU UNEQUIVOCALLY ACCEPT, AND AGREE TO BE BOUND BY, ALL OF THE
TERMS AND CONDITIONS OF THIS AGREEMENT. IF YOU DO NOT AGREE, DO NOT
DOWNLOAD, INSTALL, COPY, DISTRIBUTE OR USE THE DATA FILES OR SOFTWARE.

Permission is hereby granted, free of charge, to any person obtaining a
copy of data files and any associated documentation (the "Data Files") or
software and any associated documentation (the "Software") to deal in the
Data Files or Software without restriction, including without limitation
the rights to use, copy, modify, merge, publish, distribute, and/or sell
copies of the Data Files or Software, and to permit persons to whom the
Data Files or Software are furnished to do so, provided that either (a)
this copyright and permission notice appear with all copies of the Data
Files or Software, or (b) this copyright and permission notice appear in
associated Documentation.

THE DATA FILES AND SOFTWARE ARE PROVIDED "AS IS", WITHOUT WARRANTY OF ANY
KIND, EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF
MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT OF
THIRD PARTY RIGHTS.

IN NO EVENT SHALL THE COPYRIGHT HOLDER OR HOLDERS INCLUDED IN THIS NOTICE
BE LIABLE FOR ANY CLAIM, OR ANY SPECIAL INDIRECT OR CONSEQUENTIAL DAMAGES,
OR ANY DAMAGES WHATSOEVER RESULTING FROM LOSS OF USE, DATA OR PROFITS,
WHETHER IN AN ACTION OF CONTRACT, NEGLIGENCE OR OTHER TORTIOUS ACTION,
ARISING OUT OF OR IN CONNECTION WITH THE USE OR PERFORMANCE OF THE DATA
FILES OR SOFTWARE.

Except as contained in this notice, the name of a copyright holder shall
not be used in advertising or otherwise to promote the sale, use or other
dealings in these Data Files or Software without prior written
authorization of the copyright holder.
```

## CSS lexer adapter

`github.com/tdewolff/parse/v2` `v2.25.0` is MIT-licensed. Weld uses its CSS
lexer in `internal/css`. Include the following notice in distributions that
incorporate the adapter.
The text is verbatim from the pinned module's [`LICENSE.md`](https://github.com/tdewolff/parse/blob/v2.25.0/LICENSE.md).

```text
Copyright (c) 2015 Taco de Wolff

 Permission is hereby granted, free of charge, to any person
 obtaining a copy of this software and associated documentation
 files (the "Software"), to deal in the Software without
 restriction, including without limitation the rights to use,
 copy, modify, merge, publish, distribute, sublicense, and/or sell
 copies of the Software, and to permit persons to whom the
 Software is furnished to do so, subject to the following
 conditions:

 The above copyright notice and this permission notice shall be
 included in all copies or substantial portions of the Software.

 THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND,
 EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES
 OF MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND
 NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS OR COPYRIGHT
 HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY,
 WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING
 FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR
 OTHER DEALINGS IN THE SOFTWARE.
```

## Linux D-Bus services

`github.com/godbus/dbus/v5` `v5.2.4` is BSD-2-Clause. Weld uses it for
AT-SPI, portal file pickers, tray items and notifications. Include this notice with any
source redistribution of the module or binary distribution incorporating it.
The following text is verbatim from the pinned module's
[`LICENSE`](https://github.com/godbus/dbus/blob/v5.2.4/LICENSE).

```text
Copyright (c) 2013, Georg Reinke (<guelfey at gmail dot com>), Google
All rights reserved.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions
are met:

1. Redistributions of source code must retain the above copyright notice,
this list of conditions and the following disclaimer.

2. Redistributions in binary form must reproduce the above copyright
notice, this list of conditions and the following disclaimer in the
documentation and/or other materials provided with the distribution.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS
"AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT
LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR
A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT
HOLDER OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL,
SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT LIMITED
TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE, DATA, OR
PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY THEORY OF
LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT (INCLUDING
NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE OF THIS
SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
```

## Test and tooling dependencies

These additional `go.mod` pins are not in the packaged apps' module closures.
If distributing test binaries, build tools, or vendored dependencies, inventory
what actually ships and include the corresponding upstream texts. The local
module cache provides the following evidence:

| Module and pin | Upstream evidence |
| --- | --- |
| `github.com/onsi/ginkgo/v2` `v2.39.1`; `github.com/onsi/gomega` `v1.47.1` | Identical MIT `LICENSE` files. |
| `github.com/tdewolff/test` `v1.0.12` | Upstream parse test dependency; its MIT `LICENSE.md` matches the CSS lexer notice above. |
| `github.com/Masterminds/semver/v3` `v3.5.0`; `github.com/go-task/slim-sprig/v3` `v3.0.0` | Separate MIT `LICENSE.txt` files. |
| `github.com/go-logr/logr` `v1.4.4`; `github.com/google/pprof` `v0.0.0-20261211224611-a146631e369a` | Apache-2.0 `LICENSE` files. `pprof` is a tooling/graph pin, not in the inspected `go test` package closure. |
| `github.com/google/go-cmp` `v0.7.0` | Its own BSD-3-Clause `LICENSE` (different copyright notice from Go's). |
| `go.yaml.in/yaml/v3` `v3.0.6` | Both MIT and Apache-2.0: the module's `LICENSE` identifies the MIT-covered libyaml ports and applies Apache-2.0 to the remaining files. Include that `LICENSE`, the full Apache-2.0 text, and the applicable upstream `NOTICE` when redistributing the module or a test binary incorporating it. |
| `golang.org/x/mod` `v0.44.0`; `golang.org/x/net` `v0.65.0`; `golang.org/x/sync` `v0.25.0`; `golang.org/x/tools` `v0.54.0` | BSD-3-Clause `LICENSE` and additional `PATENTS` files. |

### YAML upstream NOTICE

Verbatim from `go.yaml.in/yaml/v3` v3.0.6, `NOTICE`. This attribution does not
replace that module's `LICENSE`.

```text
Copyright 2011-2016 Canonical Ltd.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
```

## Native SDL libraries

The packaged apps dynamically load system SDL3, SDL3_ttf, and SDL3_image.
Depending on separately installed system libraries does not itself ship them.
The local installed packages' license files identify each library as using the
zlib license; these files provide evidence for the system build, not for every
possible bundle. If shipping SDL libraries (including in an installer, image,
or a statically linked artifact), use the exact license and notices for the
copies actually shipped. Do not misrepresent the origin, mark altered source
versions, and retain the notice intact in source redistributions. The zlib
license asks for, but does not require, product-documentation acknowledgment.

Also inventory the libraries and other components shipped inside or alongside
SDL for that build, including any bundled codecs and font/text libraries such
as FreeType or HarfBuzz; honor the terms of the actual dependencies and linked
components, not just SDL's zlib terms. On Linux amd64, the optional Wayland
transfer adapter also loads the system's `libwayland-client.so.0`. Weld does
not bundle that library.

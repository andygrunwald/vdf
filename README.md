# vdf: A Lexer and Parser for Valves Data Format (known as vdf)

[![Testing](https://github.com/andygrunwald/vdf/actions/workflows/testing.yml/badge.svg?branch=main)](https://github.com/andygrunwald/vdf/actions/workflows/testing.yml)
[![GoDoc](https://pkg.go.dev/badge/github.com/andygrunwald/vdf/v2?utm_source=godoc)](https://pkg.go.dev/github.com/andygrunwald/vdf/v2)
[![Go Report Card](https://img.shields.io/badge/go%20report-A+-brightgreen.svg?style=flat)](https://goreportcard.com/report/github.com/andygrunwald/vdf/v2)

A Lexer, Parser and Writer for [Valves Data Format (known as vdf)](https://developer.valvesoftware.com/wiki/KeyValues) written in Go.

## Table of Contents

- [Table of Contents](#table-of-contents)
- [Installation](#installation)
- [Usage](#usage)
	- [Parsing](#parsing)
	- [Writing](#writing)
	- [Parsing behavior](#parsing-behavior)
- [API-Documentation](#api-documentation)
- [Development](#development)
	- [Unit testing](#unit-testing)
	- [Fuzzing tests](#fuzzing-tests)
- [Used by](#used-by)
- [Press](#press)
- [VDF parser in other languages](#vdf-parser-in-other-languages)
- [Inspiration](#inspiration)
- [License](#license)

## Installation

It is go gettable

```
$ go get github.com/andygrunwald/vdf/v2
```

## Usage

### Parsing

Given a file named [`gamestate_integration_consolesample.cfg`](testdata/gamestate_integration_consolesample.cfg) with content:

```
"Console Sample v.1"
{
	"uri" 		"http://127.0.0.1:3000"
	"timeout" 	"5.0"
	"buffer"  	"0.1"
	"throttle" 	"0.5"
	"heartbeat"	"60.0"
	[...]
}
```

Can be parsed with this Go code:

```go
package main

import (
	"fmt"
	"os"

	"github.com/andygrunwald/vdf/v2"
)

func main() {
	f, err := os.Open("gamestate_integration_consolesample.cfg")
	if err != nil {
		panic(err)
	}

	p := vdf.NewParser(f)
	m, err := p.Parse()
	if err != nil {
		panic(err)
	}

	fmt.Println(m)
}
```

And it will output:

```
map[
	Console Sample v.1:map[
		uri:http://127.0.0.1:3000
		timeout:5.0
		buffer:0.1
		throttle:0.5
		heartbeat:60.0
		[...]
	]
]
```

### Writing

`vdf.Write` renders a map in the shape `Parse` returns back as VDF text.
Parsing the output yields the same map again, so you can read a file, change it and write it back:

```go
m, err := vdf.NewParser(f).Parse()
if err != nil {
	panic(err)
}

m["Console Sample v.1"].(map[string]any)["timeout"] = "10.0"

if err := vdf.Write(os.Stdout, m); err != nil {
	panic(err)
}
```

The map must hold exactly one root key whose value is a map, and every other value must be a `string` or a `map[string]any`.
Keys and strings must be valid UTF-8 without NUL bytes.
Otherwise `Write` returns `vdf.ErrUnsupportedValue` and writes nothing.
Keys are written in sorted order, so equal maps produce equal output.

### Parsing behavior

The parser follows Valve's KeyValues reader:

- **Invalid input is an error, never a partial result.** An unterminated section, a key without a value or a stray token returns `vdf.ErrNotValidFormat`; a failing reader returns its read error.
- **Unquoted strings** run to the next whitespace, quotation mark or curly brace, so values like `5.0`, `-1` or `|gameinfo_path|.` are read whole.
- **Platform conditionals** such as `[$WIN32]` are skipped. The entry they guard is kept, whatever the platform.
- **Duplicate sections are merged recursively.** For duplicate keys, the later value wins.
- `//` comments, a UTF-8 byte order mark and `\r\n` line endings are supported.

## API-Documentation

The official Go package documentation can be found at https://pkg.go.dev/github.com/andygrunwald/vdf/v2.

## Development

### Unit testing

To run the local unit tests, execute

```sh
$ make test
```

To run the local unit tests and view the unit test code coverage in your local web browser, execute

```sh
$ make test-coverage-html
```

### Fuzzing tests

This library implements [Go fuzzing](https://go.dev/doc/security/fuzz/) for the lexer and the parser (`Fuzz*` functions in `lexer_test.go` and `parser_test.go`).

The fuzzing corpus is stored in [`testdata/fuzz/<FuzzTest>/`](testdata/fuzz/).
Every regular test run (`go test ./...` or `make test`) replays all corpus entries as regression tests.
CI does exactly that on every pull request and every push to `main`, but it does not fuzz (fuzzing is too expensive on GitHub Actions).

To fuzz locally, run

```sh
$ make fuzz                  # Fuzz all fuzz tests for 3 minutes in total
$ make fuzz FUZZ_MINUTES=30  # Fuzz all fuzz tests for 30 minutes in total
```

`make fuzz` splits the time evenly across all fuzz tests.
Afterwards it copies the new inputs that Go found interesting (stored in `$(go env GOCACHE)/fuzz`) into `testdata/fuzz/`.
Commit them to grow the corpus.

If fuzzing finds a failure, Go writes the failing input to `testdata/fuzz/<FuzzTest>/` and stops.
Reproduce it with `go test -run=<FuzzTest>/<file name>`, fix the bug and commit the input together with the fix as a regression test.

`make clean-fuzzing` cleans the Go test and fuzzing cache (corpus entries that have not been copied to `testdata/fuzz` are lost).
Fuzzing requires a platform with coverage instrumentation (amd64 or arm64).

## Used by

A selection of projects that use this library:

* [CryoByte33/steam-deck-utilities](https://github.com/CryoByte33/steam-deck-utilities): Improves performance and manages storage on the Steam Deck
* [markus-wa/demoinfocs-golang](https://github.com/markus-wa/demoinfocs-golang): Counter-Strike 2 demo parser (used in its examples)
* [luskaner/ageServer](https://github.com/luskaner/ageServer): Server for offline multiplayer in Age of Empires
* [satisfactorymodding/SatisfactoryModManager](https://github.com/satisfactorymodding/SatisfactoryModManager): Mod manager for Satisfactory
* [ZaparooProject/zaparoo-core](https://github.com/ZaparooProject/zaparoo-core): Core service of Zaparoo
* [xypwn/filediver](https://github.com/xypwn/filediver): Extracts models, audio, video and textures from Helldivers 2

## Press

* Podcast: [Engineering Kiosk Episode "#42 Lexer, Parser und Open Source in Counterstrike" (25th of October 2022, German Software Engineering Podcast)](https://engineeringkiosk.dev/podcast/episode/42-lexer-parser-und-open-source-in-counterstrike/?pk_campaign=github_vdf)

## VDF parser in other languages

* PHP and JavaScript: [rossengeorgiev/vdf-parser](https://github.com/rossengeorgiev/vdf-parser)
* PHP: [wonderfulfrog/keyvalues-php](https://github.com/wonderfulfrog/keyvalues-php)
* PHP: [lukezbihlyj/vdf-parser](https://github.com/lukezbihlyj/vdf-parser)
* PHP: [EXayer/vdf-converter](https://github.com/EXayer/vdf-converter)
* C#: [sanmadjack/VDF](https://github.com/sanmadjack/VDF)
* C#: [shravan2x/Gameloop.Vdf](https://github.com/shravan2x/Gameloop.Vdf)
* C#: [Indieteur/Steam-Apps-Management-API](https://github.com/Indieteur/Steam-Apps-Management-API)
* C#: [GerhardvanZyl/Steam-VDF-Converter](https://github.com/GerhardvanZyl/Steam-VDF-Converter)
* C++: [TinyTinni/ValveFileVDF](https://github.com/TinyTinni/ValveFileVDF)
* Java: [DHager/hl2parse](https://github.com/DHager/hl2parse)
* JavaScript [node-steam/vdf](https://github.com/node-steam/vdf)
* JavaScript: [Corecii/steam-binary-vdf-ts](https://github.com/Corecii/steam-binary-vdf-ts)
* JavaScript: [RoyalBingBong/vdfplus](https://github.com/RoyalBingBong/vdfplus)
* JavaScript: [key-values/key-values-ts](https://github.com/key-values/key-values-ts)
* Python: [ValvePython/vdf](https://github.com/ValvePython/vdf)
* Python: [gorgitko/valve-keyvalues-python](https://github.com/gorgitko/valve-keyvalues-python)
* Python: [noriah/PyVDF](https://github.com/noriah/PyVDF)
* Go: [marshauf/keyvalues](https://github.com/marshauf/keyvalues)
* Go: [Jleagle/steam-go](https://github.com/Jleagle/steam-go/)
* Go: [Wakeful-Cloud/vdf](https://github.com/Wakeful-Cloud/vdf)
* Rust: [CosmicHorrorDev/vdf-rs](https://github.com/CosmicHorrorDev/vdf-rs)
* Rust: [Corecii/steam_vdf](https://github.com/Corecii/steam_vdf)
* Other (VS-Code Extension): [cooolbros/vscode-vdf](https://github.com/cooolbros/vscode-vdf)
* And some more: [Github search for vdf valve](https://github.com/search?p=1&q=vdf+valve&ref=searchresults&type=Repositories&utf8=%E2%9C%93)

## Inspiration

The code is inspired by [@benbjohnson](https://github.com/benbjohnson)'s article [Handwritten Parsers & Lexers in Go](https://blog.gopheracademy.com/advent-2014/parsers-lexers/) and his example [sql-parser](https://github.com/benbjohnson/sql-parser).
Thank you Ben!

## License

This project is released under the terms of the [MIT license](LICENSE).

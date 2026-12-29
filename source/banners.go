package opendecrypt

import _ "embed"

//go:embed ASCII/01-boot.txt
var Boot string

//go:embed ASCII/02-vault.txt
var Vault string

//go:embed ASCII/03-terminal.txt
var Terminal string

//go:embed ASCII/04-key.txt
var Key string

//go:embed ASCII/05-ram.txt
var RAM string

//go:embed ASCII/06-panic.txt
var Panic string

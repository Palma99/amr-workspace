# Agent Multi Repo Workspace

CLI in Go per creare workspace con più repository dedicati allo sviluppo con agenti.

La CLI usa [Cobra](https://github.com/spf13/cobra) per comandi, help e completion
e [Viper](https://github.com/spf13/viper) per leggere e scrivere la configurazione TOML.

## Requisiti

- Go 1.26 o successivo per compilare.
- Git disponibile nel PATH per aggiungere repository.

## Installazione

```sh
go install ./cmd/amr-workspace
```

Il binario viene installato in `GOBIN`, oppure in `$(go env GOPATH)/bin` se
`GOBIN` non è impostato. Aggiungi questa directory al PATH.

## Utilizzo

```sh
amr-workspace create my-workspace
cd my-workspace
amr-workspace add https://github.com/example/backend.git
amr-workspace add git@github.com:example/frontend.git
```

`create` genera questa struttura senza sovrascrivere directory esistenti:

```text
my-workspace/
├── agents/
├── docs/
├── config.toml
├── agents.md
└── repositories/
```

`config.toml` contiene il nome del workspace e la versione del formato.
La configurazione viene validata prima di aggiungere repository: errori di
sintassi, nomi non validi e versioni non supportate interrompono il comando.
Il formato rimane compatibile con i workspace della prima versione:

```toml
version = 1
name = "my-workspace"
```

`add` clona il repository in `repositories/<nome>` e aggiunge un collegamento
a `agents.md`, preservando le istruzioni già presenti. Funziona anche dalle
sottodirectory del workspace e accetta percorsi Git locali, risolti rispetto
alla directory corrente. L'autenticazione SSH/HTTPS è gestita da Git.

`create` genera `agents.md` dal template incorporato
[`internal/bootstrap/templates/agents.md`](internal/bootstrap/templates/agents.md)
usando `text/template` di Go. La variabile `{{ .WorkspaceName }}` contiene il nome
del workspace. Il file generato include la struttura, le indicazioni per lavorare
nei singoli repository e una sezione per il loro indice. Per distribuire modifiche
al template occorre ricompilare la CLI; i workspace già creati conservano il proprio file.

Questa prima versione va usata con un comando alla volta sullo stesso workspace.
Le directory `agents/` e `docs/` sono inizialmente vuote: la gestione di skill
e strumenti sarà aggiunta in seguito.

## Sviluppo

```sh
go run ./cmd/amr-workspace --help
go run ./cmd/amr-workspace create --help
go test ./...
go vet ./...
```

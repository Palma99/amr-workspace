# Agent Multi Repo Workspace

CLI in Go per creare workspace con più repository dedicati allo sviluppo con agenti.

La CLI usa [Cobra](https://github.com/spf13/cobra) per comandi, help e completion
e [Viper](https://github.com/spf13/viper) per leggere e scrivere la configurazione TOML.

## Requisiti

- Go 1.26 o successivo per compilare.
- Git disponibile nel PATH per rilevare o aggiungere repository.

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
amr-workspace add https://github.com/example/backend.git --description "API e logica applicativa"
amr-workspace add git@github.com:example/frontend.git --description "Interfaccia web"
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

## Inizializzare una cartella esistente

```sh
cd cartella-con-repository
amr-workspace init
# Oppure, da un'altra directory:
amr-workspace init ./cartella-con-repository --recursive --name mia-piattaforma
```

`init` registra i repository nei loro percorsi attuali, senza spostarli o modificarli.
La scansione predefinita cerca nelle sottocartelle immediate e nella directory
standard `repositories/`. `--recursive` cerca più in profondità, fermandosi quando
trova un repository per non includerne i submodule. Riconosce anche i Git worktree;
ignora collegamenti simbolici, directory nascoste, `node_modules/` e `vendor/`.
La scansione riguarda le copie di lavoro con `.git`, non i repository bare.

Il nome predefinito è quello della cartella; usa `--name` per specificarne un altro.
Vengono create solo le directory di supporto `agents/` e `docs/` mancanti.
I conflitti con file esistenti o configurazioni non riconosciute producono un errore.

## Configurazione e indice

`config.toml` contiene il nome del workspace, la versione del formato e l'elenco
dei repository con percorsi relativi alla radice del workspace.
La configurazione viene validata prima di aggiungere repository: errori di
sintassi, nomi non validi e versioni non supportate interrompono il comando.
Il formato rimane compatibile con i workspace della prima versione:

```toml
version = 1
name = "my-workspace"

[[repositories]]
name = "backend"
path = "apps/backend"
url = "git@github.com:example/backend.git"
description = "API e logica applicativa"
```

`init` rileva l'URL di `origin`; se assente, il campo `url` rimane omesso.
Le credenziali HTTP(S), le password negli URL SSH, i parametri query e i frammenti
vengono esclusi dagli URL salvati nella configurazione del workspace.
Le descrizioni dei progetti rilevati vanno compilate in `config.toml`; l'indice
mostra `Description not set.` finché non vengono specificate.

Rilancia `init` per rilevare nuovi repository e aggiornare l'indice dopo aver
modificato le descrizioni. Le voci già registrate, le descrizioni e gli URL
espliciti vengono conservati; i repository non più rilevati non vengono rimossi
automaticamente. Per eliminarli dall'indice, rimuovi la voce dalla configurazione.
La configurazione TOML viene riscritta: i commenti e la formattazione possono cambiare.

`add` clona il repository in `repositories/<nome>`, creandone la directory padre
se necessario, e ne registra URL, percorso e descrizione. Funziona anche dalle
sottodirectory del workspace e accetta percorsi Git locali, risolti rispetto
alla directory corrente. L'autenticazione SSH/HTTPS è gestita da Git.

`create` e `init` generano `agents.md` dal template incorporato
[`internal/bootstrap/templates/agents.md`](internal/bootstrap/templates/agents.md)
usando `text/template` di Go. La variabile `{{ .WorkspaceName }}` contiene il nome
del workspace e `{{ .Repositories }}` l'elenco per l'indice. Il file generato include la struttura, le indicazioni per lavorare
nei singoli repository e una sezione per il loro indice. Per distribuire modifiche
al template occorre ricompilare la CLI. Nei workspace esistenti viene aggiornata
solo la sezione compresa tra i marcatori `amr-workspace:repositories:start` e
`amr-workspace:repositories:end`; il testo esterno viene conservato. Se il file
non ha marcatori, la sezione viene aggiunta in fondo senza rimuovere elenchi manuali.

Questa prima versione va usata con un comando alla volta sullo stesso workspace.
Le directory `agents/` e `docs/` sono inizialmente vuote: la gestione di skill
e strumenti sarà aggiunta in seguito.

## Sviluppo

```sh
go run ./cmd/amr-workspace --help
go run ./cmd/amr-workspace create --help
go run ./cmd/amr-workspace init --help
go test ./...
go vet ./...
```

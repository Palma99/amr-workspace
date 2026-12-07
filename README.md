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
amr-workspace add git@github.com:example/frontend.git --description "Interfaccia web" --tag web
```

`create` genera questa struttura senza sovrascrivere directory esistenti e
inizializza il workspace come repository Git, da condividere con il team
(vedi [Lavorare in team](#lavorare-in-team); `--no-git` lo evita):

```text
my-workspace/
├── agents/
├── docs/
├── config.toml
├── AGENTS.md
├── .gitignore
└── repositories/
```

Per entrare in un workspace già condiviso dal team basta un comando:

```sh
amr-workspace clone git@github.com:example/platform-workspace.git
```

## Inizializzare una cartella esistente

```sh
cd cartella-con-repository
amr-workspace init
# Oppure, da un'altra directory:
amr-workspace init ./cartella-con-repository --recursive --name mia-piattaforma
# Per inserire le descrizioni durante l'inizializzazione:
amr-workspace init --with-descriptions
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

`--with-descriptions` chiede una descrizione per ogni repository trovato dalla
scansione e funziona anche con `--recursive`. Le risposte vengono salvate in
`config.toml` e riportate nell'indice. Premendo Invio senza testo viene usato
`Description not set.` nell'indice; nella configurazione la descrizione resta vuota.
Se una descrizione è già presente, viene mostrata prima della domanda: una risposta
vuota la sostituisce comunque con il placeholder. Senza il flag, `init` mantiene
le descrizioni esistenti e non richiede input.

Se l'input termina prima di aver risposto a tutte le domande o il comando viene
interrotto durante l'inserimento, configurazione e indice non vengono modificati.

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
Le descrizioni dei progetti rilevati possono essere inserite con
`init --with-descriptions` oppure compilate in `config.toml`; l'indice mostra
`Description not set.` finché non vengono specificate.

Rilancia `init` per rilevare nuovi repository e aggiornare l'indice dopo aver
modificato le descrizioni. Le voci già registrate, le descrizioni e gli URL
espliciti vengono conservati; i repository non più rilevati non vengono rimossi
automaticamente. Per eliminarli dall'indice, rimuovi la voce dalla configurazione.
Un file TOML viene riscritto solo se i suoi valori cambiano; in quel caso commenti
e formattazione possono cambiare.

`add` clona il repository in `repositories/<nome>`, creandone la directory padre
se necessario, e ne registra URL, percorso e descrizione. I repository con un URL
condivisibile finiscono in `config.toml`; gli altri, e quelli aggiunti con
`--local`, in `config.local.toml` (vedi [Lavorare in team](#lavorare-in-team)). Funziona anche dalle
sottodirectory del workspace e accetta percorsi Git locali, risolti rispetto
alla directory corrente. L'autenticazione SSH/HTTPS è gestita da Git.

Per collegare un progetto locale esistente, anche esterno al workspace:

```sh
amr-workspace add /percorso/backend --link --description "API e logica applicativa"
```

`--link` crea `repositories/<nome>` come link simbolico alla copia di lavoro
originale, senza clonarla. Accetta anche percorsi relativi alla directory corrente
e Git worktree. Il repository originale deve esistere e il percorso deve indicarne
la radice. Il link usa il percorso assoluto risolto, che viene registrato come
`target` con `type = "symlink"` in `config.local.toml`, perché vale solo su questa
macchina; l'URL viene letto da `origin`, se presente.
Le modifiche ai file attraverso il link agiscono sul progetto originale.

`init` conserva i link registrati nella configurazione, anche quando il target
non è più disponibile, senza seguire altri link durante la scansione. Se sposti
il progetto originale, occorre aggiornare il collegamento e il relativo `target`.
Esegui i comandi AMR dalla cartella del workspace: dentro un link, l'ambiente
potrebbe risolvere la directory corrente nel percorso esterno originale.

## Escludere un repository

```sh
amr-workspace exclude backend
amr-workspace exclude apps/esperimenti
# Anche alla prima inizializzazione (flag ripetibile):
amr-workspace init --recursive --exclude apps/esperimenti
# Per annullare l'esclusione, usa il percorso salvato:
amr-workspace exclude apps/esperimenti --remove
amr-workspace init --recursive
```

`exclude` accetta il nome di un repository registrato oppure un percorso relativo
alla radice del workspace, anche non ancora presente. I nomi ambigui richiedono
il percorso. Salva i percorsi in `excluded_repositories` in `config.toml`, condiviso
con il team, e rimuove le registrazioni corrispondenti da configurazione e indice.
Le directory escluse e tutti i loro discendenti vengono saltati prima della scansione
Git, anche con `--recursive` e `--with-descriptions`. I file dei repository restano
intatti e i percorsi esclusi sono ignorati anche dal Git del workspace.

I percorsi sono letterali: non sono ammessi glob, percorsi assoluti o esterni al
workspace. Ripetere un'esclusione non aggiunge duplicati. `--remove` toglie solo
la regola con quel percorso; eventuali regole su directory superiori restano attive.
Per registrare nuovamente il progetto occorre poi eseguire `init`; i collegamenti
simbolici richiedono invece di ripristinare la loro voce in `config.local.toml`.

## Riorganizzare i repository esistenti

Esegui questi comandi dalla radice di un workspace già inizializzato:

```sh
amr-workspace reorganize --dry-run
amr-workspace reorganize
```

`--dry-run` mostra il piano e i conflitti senza creare directory, spostare progetti
o scrivere configurazione e indice. Senza il flag, `reorganize` sposta i repository
registrati in `config.toml` sotto `repositories/`, mantenendo il nome della directory
originale: per esempio `apps/backend` diventa `repositories/backend`. Quelli già
presenti sotto `repositories/` restano dove sono, anche se in sottocartelle.

Prima di spostare controlla tutto il piano. Destinazioni occupate, nomi in conflitto,
percorsi mancanti o repository registrati sovrapposti bloccano l'intera operazione.
Le operazioni bloccate restituiscono un codice diverso da zero. Non vengono
sovrascritte directory esistenti e non viene eseguito alcun clone, pull o commit.

Vengono saltati i link simbolici, i Git worktree, i repository principali con
worktree collegati, i submodule e i progetti che ne contengono. Sono segnalati e
lasciati in posizione anche layout Git particolari, operazioni Git in corso e
progetti il cui spostamento interromperebbe un link simbolico registrato.
Il riepilogo distingue `planned`, `moved`, `unchanged`, `skipped` e `blocked`.

Lo spostamento conserva storia Git, modifiche staged e unstaged e file non tracciati.
Al termine aggiorna i percorsi nella configurazione e nella sezione gestita di
`AGENTS.md`, preservando nomi, descrizioni, URL e istruzioni personalizzate.
Se uno spostamento o il salvataggio finale fallisce, tenta di riportare i repository
già spostati nei percorsi originali, riportando eventuali errori di ripristino.
Le cartelle intermedie rimaste vuote, come `apps/`, vengono conservate.

Il comando non riscrive percorsi in script, file IDE, dipendenze locali o altri
collegamenti non registrati: questi riferimenti possono richiedere un aggiornamento
manuale dopo lo spostamento. Evita modifiche concorrenti durante la riorganizzazione.

## Rimuovere i file AMR

Dalla radice del workspace:

```sh
amr-workspace clean --dry-run
amr-workspace clean
```

`clean` rimuove `config.toml`, inclusi l'elenco dei progetti e le descrizioni salvate.
Rimuove anche `AGENTS.md` quando contiene solo il template generato. Se contiene
istruzioni personalizzate, elimina la sezione gestita dell'indice e conserva il
testo dell'utente. Il testo iniziale del template viene eliminato solo se ancora
riconoscibile: boilerplate modificato o proveniente da altri template viene
conservato. Marcatori dell'indice malformati interrompono la pulizia prima delle scritture.

Le directory `agents/`, `docs/` e `repositories/` vengono rimosse solo se vuote e
non registrate esse stesse come progetto. Repository, storia Git, modifiche locali,
link simbolici e directory con contenuti vengono conservati. I progetti spostati
con `reorganize` restano nella posizione attuale.

`--dry-run` mostra le azioni `remove`, `update` e `keep` senza modificare nulla.
La pulizia richiede una configurazione AMR valida nella directory corrente;
non cerca né pulisce workspace nelle directory superiori. Non disinstalla la CLI.
Se la rimozione della configurazione fallisce dopo la modifica dell'indice, tenta
di ripristinare `AGENTS.md` com'era prima dell'operazione.

Vengono rimossi anche `config.local.toml`, `agents.local.md` e i blocchi gestiti di
`.gitignore` e `.git/info/exclude`; `.gitignore` viene eliminato solo se non contiene
altre regole. Il repository Git del workspace non viene toccato.

## Aggiornare i repository

```sh
amr-workspace update
```

`update` visita in sequenza tutti i repository registrati in `config.toml` ed esegue
un pull del branch corrente dal suo upstream, usando solo fast-forward. Funziona
anche sui repository aggiunti con `--link`: viene aggiornata la copia originale.

I progetti con modifiche staged, unstaged, file non tracciati o modifiche nei
submodule vengono saltati prima del pull, senza eseguire il fetch. I file ignorati
da Git non impediscono l'aggiornamento. Vengono saltati anche i repository con
operazioni Git in corso, HEAD detached o senza un upstream disponibile.

Il comando mantiene i commit locali: se il branch diverge dall'upstream, segnala
un errore. Disabilita rebase, squash e autostash, e non aggiorna ricorsivamente le
copie di lavoro dei submodule. Lo stesso working tree registrato con più percorsi
viene elaborato una sola volta.

Per ciascun progetto mostra `updated`, `unchanged`, `skipped` o `failed`, seguito
da un riepilogo. Un errore non interrompe gli altri aggiornamenti; al termine il
comando restituisce un codice diverso da zero se almeno un progetto è fallito.
I progetti saltati non sono considerati errori. L'interruzione con Ctrl+C ferma
l'elaborazione dei progetti successivi.

Con `--tag` vengono aggiornati solo i repository che hanno almeno uno dei tag
indicati, per esempio `amr-workspace update --tag backend,shared`. Un tag che non
corrisponde a nessun repository produce un errore, per evidenziare i refusi.

`create` e `init` generano `AGENTS.md` dal template incorporato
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

## Raggruppare i repository con i tag

I tag raggruppano repository correlati, per esempio `backend`, `mobile` o `shared`:

```sh
amr-workspace add git@github.com:example/api.git --tag backend,shared
amr-workspace tag add frontend web shared
amr-workspace tag remove api shared
amr-workspace tag list
```

Il repository si indica con il nome oppure con il percorso relativo al workspace;
se più repository hanno lo stesso nome serve il percorso. I tag si separano con
spazi o virgole e vengono salvati in minuscolo, ordinati e senza duplicati.
Sono ammessi lettere, cifre, punti, trattini e underscore, con una lettera o una
cifra iniziale. In `config.toml` compaiono come `tags = ["backend", "shared"]`
nella voce del repository e possono essere modificati anche a mano.

Nell'indice di `AGENTS.md` ogni repository riporta i suoi tag e, se ne esiste
almeno uno, la sezione gestita include l'elenco "Repositories by tag", che indica
all'agente da quali repository partire quando un'attività riguarda un'area.
`update --tag` usa gli stessi tag per selezionare i repository da aggiornare.

## Integrazione con i tool di agenti

Ogni tool di agenti legge il proprio file di istruzioni nella radice del progetto.
`integrate` crea questi file in modo che carichino `AGENTS.md`, senza duplicarlo:

| Nome     | File        | Tool                                          | Contenuto                         |
| -------- | ----------- | --------------------------------------------- | --------------------------------- |
| `agents` | `AGENTS.md` | Codex, Cursor, GitHub Copilot e altri         | indice principale, già disponibile      |
| `claude` | `CLAUDE.md` | Claude Code                                   | import `@AGENTS.md`               |
| `gemini` | `GEMINI.md` | Gemini CLI                                    | import `@./AGENTS.md`             |

```sh
amr-workspace create my-workspace --integrate claude,agents
amr-workspace init --integrate gemini
amr-workspace integrate claude gemini
amr-workspace integrate --list
amr-workspace integrate --remove gemini
```

I tool abilitati vengono salvati in `config.toml` come `integrations = [...]`.
`integrate` senza argomenti, e ogni `init`, ricreano i file mancanti dei tool
abilitati. Se il file esiste già, le istruzioni presenti vengono conservate e
l'import viene aggiunto in fondo, tra i marcatori `amr-workspace:integration:start`
e `amr-workspace:integration:end`. `--remove` toglie solo quel blocco, ed elimina
il file se non contiene altro. Prima di scrivere viene controllato tutto: marcatori
malformati o link simbolici non creati da AMR bloccano il comando senza modifiche.

`AGENTS.md` è sempre l’indice principale del workspace. L’integrazione `agents`
è già soddisfatta e non crea file o collegamenti aggiuntivi; rimuoverla non elimina
l’indice.

`clean` rimuove anche i blocchi e i link creati dalle integrazioni, conservando
il resto del contenuto dei file.

## Lavorare in team

Il workspace stesso è un repository Git: il team condivide indice, descrizioni,
tag, integrazioni, skill e documentazione, mentre ogni repository resta un clone
indipendente con la propria storia.

| File                  | Condiviso | Contenuto                                               |
| --------------------- | --------- | ------------------------------------------------------- |
| `config.toml`         | sì        | nome, repository con URL condivisibile, tag, integrazioni |
| `AGENTS.md`           | sì        | indice dei repository condivisi e istruzioni per gli agenti |
| `agents/`, `docs/`    | sì        | skill, strumenti e documentazione del team              |
| `CLAUDE.md`, `GEMINI.md` | sì     | integrazioni con i tool di agenti                       |
| `.gitignore`          | sì        | esclude i repository condivisi e i file locali          |
| `config.local.toml`   | no        | link e repository presenti solo su questa macchina      |
| `agents.local.md`     | no        | indice dei repository locali, generato                  |

Chi crea il workspace:

```sh
amr-workspace create platform --integrate claude,agents
cd platform
amr-workspace add git@github.com:example/api.git --tag backend --description "API pubblica"
git add . && git commit -m "Workspace del team"
git remote add origin git@github.com:example/platform-workspace.git
git push -u origin main
```

Oppure, partendo da una cartella esistente: `git init`, poi `amr-workspace init`.

Chi entra nel team:

```sh
amr-workspace clone git@github.com:example/platform-workspace.git
# Solo alcune aree, il resto con un sync successivo:
amr-workspace clone git@github.com:example/platform-workspace.git --tag frontend
```

Dopo un `git pull` del workspace, `amr-workspace sync` clona i repository aggiunti
dai colleghi. `sync` non sposta né elimina mai repository e si può rilanciare in
qualunque momento: crea le directory `agents/` e `docs/` mancanti, ricrea i link
locali mancanti, aggiorna indice, `.gitignore` e file di integrazione. `--update`
aggiorna anche i repository presenti, come `update`; `--tag` limita la selezione.
I repository condivisi senza URL vengono segnalati come `skipped`.

### Repository condivisi e locali

Un repository è condiviso quando ha un URL che gli altri possono clonare (SSH,
HTTPS o `host:percorso`). Sono locali, e restano fuori dai file condivisi:

- i link creati con `add --link`;
- i repository senza `origin` o con un percorso locale come URL, anche se
  rilevati da `init`;
- quelli aggiunti con `add --local`.

I workspace creati con versioni precedenti, che hanno i link in `config.toml`,
li spostano in `config.local.toml` al primo salvataggio.

### Cosa esclude Git

I repository possono stare ovunque nel workspace, per esempio nella radice dopo
`init` su una cartella esistente. Per questo il blocco gestito di `.gitignore` non
si limita a `repositories/`: viene rigenerato a ogni modifica con il percorso di
ogni repository condiviso, oltre a `config.local.toml` e `agents.local.md`.

I repository locali fuori da `repositories/` vengono esclusi in `.git/info/exclude`,
che vale solo per il proprio clone: così `.gitignore` resta identico per tutti e
aggiungere un progetto personale non lascia modifiche da committare.

Se i colleghi usano protocolli diversi, per esempio HTTPS invece di SSH, conviene
la riscrittura degli URL di Git invece di modificare la configurazione condivisa:

```sh
git config --global url."https://github.com/".insteadOf "git@github.com:"
```

## Sviluppo

```sh
go run ./cmd/amr-workspace --help
go run ./cmd/amr-workspace create --help
go run ./cmd/amr-workspace init --help
go run ./cmd/amr-workspace update --help
go run ./cmd/amr-workspace reorganize --help
go run ./cmd/amr-workspace clean --help
go run ./cmd/amr-workspace tag --help
go run ./cmd/amr-workspace integrate --help
go run ./cmd/amr-workspace sync --help
go run ./cmd/amr-workspace clone --help
go test ./...
go vet ./...
```

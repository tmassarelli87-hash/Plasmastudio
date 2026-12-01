# Plasma Theme Studio

Applicazione web per creare temi KDE Plasma 6. Il server, l'interfaccia, le librerie frontend e i template sono incorporati in un unico binario Go. La creazione manuale e lo sfondo predefinito funzionano senza servizi esterni; AI e ricerca sfondi richiedono una connessione Internet.

## Avvio

Con Go 1.22 o successivo:

```sh
CGO_ENABLED=0 go build -o plasma-theme-studio ./cmd/server
./plasma-theme-studio
```

Aprire `http://localhost:8080`. Il server ascolta solo su localhost per impostazione predefinita. Impostare `LISTEN_ADDR` per cambiarlo, ad esempio `LISTEN_ADDR=0.0.0.0:8080`; l'app non include autenticazione, quindi proteggerla prima di esporla in rete.

Per compilare per Debian Linux:

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o plasma-theme-studio-amd64 ./cmd/server
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o plasma-theme-studio-arm64 ./cmd/server
```

## Servizi opzionali

Nell'interfaccia si può selezionare Google Gemini o Anthropic Claude e inserire una chiave API personale. La chiave rimane solo nella memoria della pagina, viene inviata al server per le richieste AI e non viene salvata nel pacchetto; ricaricando la pagina va reinserita. La chiave personale ha precedenza sulla configurazione del server. I provider ricevono anche il prompt e le immagini di riferimento. Usare l'interfaccia su localhost o tramite una connessione HTTPS protetta, specialmente se il server è esposto in rete. I modelli predefiniti sono `gemini-3.1-flash-lite` e `claude-sonnet-4-5`.

- `GOOGLE_API_KEY`: abilita Gemini per la generazione da prompt e immagini. In alternativa, inserire la chiave nel file locale `key` nella directory da cui viene avviato il server. Il file non viene incorporato nel binario ed è escluso da Git; limitarne l'accesso con `chmod 600 key`.
- `OPENAI_API_KEY`: abilita OpenAI o un provider compatibile e ha precedenza su `GOOGLE_API_KEY` e sul file locale.
- `OPENAI_BASE_URL`: sovrascrive l'endpoint compatibile OpenAI del provider selezionato, inclusa la versione.
- `OPENAI_MODEL`: sovrascrive il modello predefinito (`gemini-3.1-flash-lite` per Google, `gpt-4o-mini` per OpenAI). Deve supportare output JSON e immagini.
- `WALLHAVEN_API_KEY`: chiave Wallhaven facoltativa. Le ricerche sono limitate ai risultati SFW.

Senza AI si possono modificare tutti i controlli manualmente. Se non viene caricata o selezionata un'immagine, l'AI propone una ricerca Wallhaven dal prompt e permette di scegliere un riferimento oppure continuare senza. In fondo ai risultati Wallhaven si possono caricare altre pagine mantenendo la selezione e gli sfondi già trovati. L'immagine caricata e la miniatura Wallhaven selezionata sono inviate al provider AI insieme al prompt per generare il tema e le alternative di palette. Alla rifinitura si possono selezionare le proposte o modificare manualmente colori, opacità e raggio.

Le immagini caricate come riferimento non vengono incluse nel pacchetto. Gli sfondi Wallhaven selezionati vengono scaricati durante la generazione, sono limitati a JPEG/PNG di 20 MiB e devono rispettare le condizioni di utilizzo del rispettivo autore.

La rifinitura offre un catalogo di raccolte filtrabile per nome o stile, con anteprima sul desktop. Material Design, Tabler e Phosphor sono inclusi; Lucide, Bootstrap Icons, Heroicons e Font Awesome Free richiedono una connessione a jsDelivr o GitHub per l'anteprima e il download. Selezionare una raccolta e confermarla per includere le icone desktop disponibili nel pacchetto. Il pacchetto comprende le icone colorate con l'accento scelto, la licenza e l'attribuzione; per quelle mancanti suggerisce Breeze Dark per sfondi scuri e Breeze per quelli chiari, con scelta manuale e fallback hicolor. Installare i temi Breeze sul sistema. Sono proposte raccolte con licenze MIT, Apache-2.0 o CC-BY-4.0. Le raccolte scaricate restano in memoria fino al riavvio del server; in alternativa si può mantenere il set di sistema.

La sezione KDE Store mostra le anteprime degli autori e cerca i temi per nome; l'AI può suggerire un termine. Per importare un tema, copiare il link HTTPS diretto al file ZIP, tar.gz o tar.xz, oppure selezionare una cartella locale con un solo `index.theme`. Dopo l'anteprima, scegliere «Usa questo set» per includerlo nel pacchetto. Il tema conserva i suoi colori, i file di licenza eventualmente presenti e le proprie dipendenze da altri temi; installare tali dipendenze separatamente. La verifica delle licenze non è automatica: assicurarsi di avere i diritti necessari.

L'importazione accetta al massimo 64 MiB compressi o caricati e 128 MiB dopo l'estrazione. Sono rifiutati percorsi pericolosi, SVG non sicuri e collegamenti simbolici non risolvibili; i collegamenti validi vengono convertiti in file, mentre script e formati non necessari non vengono inclusi. Gli archivi con più temi, collegamenti a directory contenenti altri collegamenti o file non supportati potrebbero richiedere la selezione di una singola cartella estratta. L'anteprima è parziale e il set importato rimane in memoria fino al riavvio del server o alla sostituzione con altri importati.

## Installazione del tema

Scaricare ed estrarre il `.tar.gz`, quindi eseguire `./install.sh` dalla cartella estratta. Lo script installa i file nell'account corrente usando `XDG_DATA_HOME` (oppure `~/.local/share`) e, quando disponibili, invoca gli strumenti Plasma 6 per applicare tema globale, schema colori e sfondo. Il layout del pannello e l'icona Kickoff selezionata vengono inclusi nel pacchetto globale; Plasma può richiedere il ripristino esplicito del layout per applicarli a un desktop esistente. Se necessario, selezionare stile Plasma e decorazione finestra nelle Impostazioni di sistema. L'anteprima usa lo stesso sfondo predefinito del pacchetto, ma resta indicativa: non è un'istanza Plasma reale e dock, pannello laterale ed effetti finestra sono simulati. Le applicazioni che disegnano le proprie decorazioni possono ignorare Aurorae.

## Test

```sh
CGO_ENABLED=0 go test ./...
node --test tests/local-icon-preview.test.js
```

Lo sfondo predefinito proviene da [Unsplash](https://unsplash.com/photos/a-body-of-water-surrounded-by-mountains-6anudmpILw4). Alpine.js, Lucide, Tailwind CSS e DM Sans sono distribuiti localmente nelle risorse frontend.
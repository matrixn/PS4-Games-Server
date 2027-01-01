// SPDX-License-Identifier: GPL-2.0-only
(() => {
  const FLAGS = {
    en: `<svg viewBox="0 0 24 16" width="18" height="12" aria-hidden="true"><rect width="24" height="16" fill="#012169"/><path d="M0,0 L24,16 M24,0 L0,16" stroke="#fff" stroke-width="3"/><path d="M0,0 L24,16 M24,0 L0,16" stroke="#C8102E" stroke-width="1.6"/><path d="M12,0 V16 M0,8 H24" stroke="#fff" stroke-width="4.5"/><path d="M12,0 V16 M0,8 H24" stroke="#C8102E" stroke-width="2.6"/></svg>`,
    ro: `<svg viewBox="0 0 24 16" width="18" height="12" aria-hidden="true"><rect width="8" height="16" fill="#002B7F"/><rect x="8" width="8" height="16" fill="#FCD116"/><rect x="16" width="8" height="16" fill="#CE1126"/></svg>`,
    es: `<svg viewBox="0 0 24 16" width="18" height="12" aria-hidden="true"><rect width="24" height="16" fill="#AA151B"/><rect y="4" width="24" height="8" fill="#F1BF00"/></svg>`,
    fr: `<svg viewBox="0 0 24 16" width="18" height="12" aria-hidden="true"><rect width="8" height="16" fill="#0055A4"/><rect x="8" width="8" height="16" fill="#fff"/><rect x="16" width="8" height="16" fill="#EF4135"/></svg>`,
    de: `<svg viewBox="0 0 24 16" width="18" height="12" aria-hidden="true"><rect width="24" height="5.34" fill="#000"/><rect y="5.33" width="24" height="5.34" fill="#DD0000"/><rect y="10.66" width="24" height="5.34" fill="#FFCE00"/></svg>`,
    it: `<svg viewBox="0 0 24 16" width="18" height="12" aria-hidden="true"><rect width="8" height="16" fill="#009246"/><rect x="8" width="8" height="16" fill="#fff"/><rect x="16" width="8" height="16" fill="#CE2B37"/></svg>`
  };

  const LANG_META = [
    ['en', 'English'],
    ['ro', 'Română'],
    ['es', 'Español'],
    ['fr', 'Français'],
    ['de', 'Deutsch'],
    ['it', 'Italiano']
  ];

  const I18N = {
    en: {
      badge: 'PS4 11.00 + GoldHEN Guide',
      title: 'Install Playarr in 5 Simple Steps',
      subtitle: 'Quick visual guide: deploy your server, create your admin account, install the PKG on a jailbroken PS4 with GoldHEN, and connect automatically.',
      backLogin: '← Back to Sign In',
      registerBtn: 'Register',
      ctaBottomTitle: 'Ready to play?',
      ctaBottomSub: 'Open the Playarr web app to sign in, create an account, manage games, and link your PS4 console.',
      signInNow: 'Sign In →',
      registerNow: 'Create Account →',
      autoTag: 'Detected from IP',
      relTitle: 'Latest PS4 Client PKG',
      relLoading: 'Checking latest GitHub release…',
      relMirrored: 'Ready on this server',
      relGitHubOnly: 'GitHub download (mirror syncing)',
      relUnknown: 'Release info unavailable',
      relDownloadLocal: '⬇ Download PKG (Self-Hosted)',
      relDownloadBranded: '⬇ Download PKG (Pre-configured for this server)',
      relDownloadGH: 'Download from GitHub',
      relNotes: 'Release notes',
      relUpdated: 'Checked',
      yourServer: 'Your Server URL',
      copy: 'Copy',
      copied: 'Copied!',
      zoomHint: 'Click image to enlarge',
      ctaKicker: 'FIRST TIME HERE? · PS4 + GoldHEN',
      ctaTitle: 'Set up Playarr in 5 easy visual steps',
      ctaBody: 'Read the illustrated guide (6 languages) & grab the latest Playarr client PKG before signing in.',
      ctaBtn: 'Open 5-Step Guide & Download PKG →',
      ctaLatest: 'Latest client:',
      steps: [
        {
          tag: 'Server',
          title: 'Deploy Playarr Server (Docker)',
          desc: 'Start Playarr on your NAS or PC using Docker Compose and mount your PS4 `.pkg` games folder.',
          bullets: [
            'Mount your games folder as `/packages:ro` and persistent `/data`.',
            'Expose port `3000:8099` so your PS4 can reach it on your LAN.',
            'Run `docker compose up -d` and wait a few seconds.'
          ],
          img: '/guide/step1-server.jpg',
          codeTitle: 'Minimal compose.yaml',
          code: `services:\n  playarr:\n    image: ghcr.io/matrixn/ps4-games-server:latest\n    ports: ["3000:8099"]\n    environment:\n      PS4_PUBLIC_URL: "http://192.168.0.10:3000"\n    volumes:\n      - /path/to/games:/packages:ro\n      - ./data:/data\n    restart: unless-stopped`
        },
        {
          tag: 'Account',
          title: 'Create Your Admin Account',
          desc: 'Open the first-time setup link printed in the container logs to create the primary administrator account.',
          bullets: [
            'Run `docker logs playarr` to copy the `/setup?token=...` URL.',
            'Pick your username, administrator email, and a strong password (12+ chars).',
            'Sign in and run your first library scan.'
          ],
          img: '/guide/step2-admin.jpg'
        },
        {
          tag: 'USB Drive',
          title: 'Download the PKG & Copy to USB',
          desc: 'Grab the latest `PS4Game_installer-*.pkg` right from the card above and copy it to the root of a USB drive.',
          bullets: [
            'Format your USB stick as **exFAT** or **FAT32**.',
            'Place the `.pkg` directly in the **root folder** (not inside a subfolder).',
            'Safely eject the USB drive from your computer.'
          ],
          img: '/guide/step3-usb.jpg'
        },
        {
          tag: 'GoldHEN',
          title: 'Install on PS4 with GoldHEN',
          desc: 'Plug the USB drive into your jailbroken PS4 and install Playarr through the GoldHEN Package Installer.',
          bullets: [
            'Make sure **GoldHEN** is loaded on your PS4 (tested target: FW 11.00).',
            'Go to **GoldHEN → Debug Settings → Package Installer**.',
            'Select `PS4Game_installer-*.pkg` and press **X** to install.'
          ],
          img: '/guide/step4-goldhen.jpg'
        },
        {
          tag: 'Connect',
          title: 'Connect PS4 Client to Your Server',
          desc: 'Open **Playarr** on your PS4 and connect using either your Server URL or automatic local network scan.',
          bullets: [
            'Go to **Settings → Server** inside the Playarr PS4 app.',
            'Option A: Type your Server URL (shown above) manually.',
            'Option B: Press **Scan LAN / Auto-Discover** to find Playarr automatically.'
          ],
          img: '/guide/step5-connect.jpg'
        }
      ]
    },
    ro: {
      badge: 'Ghid PS4 11.00 + GoldHEN',
      title: 'Instalează Playarr în 5 pași simpli',
      subtitle: 'Ghid vizual rapid: pornești serverul, creezi contul de admin, instalezi PKG-ul pe PS4 JB cu GoldHEN și te conectezi automat.',
      backLogin: '← Înapoi la Autentificare',
      registerBtn: 'Înregistrare',
      ctaBottomTitle: 'Gata de start?',
      ctaBottomSub: 'Deschide aplicația web Playarr pentru autentificare, creare cont, gestionare jocuri și asocierea consolei PS4.',
      signInNow: 'Autentificare →',
      registerNow: 'Creează cont →',
      autoTag: 'Detectat după IP',
      relTitle: 'Ultimul release PKG (Client PS4)',
      relLoading: 'Verific ultimul release de pe GitHub…',
      relMirrored: 'Pregătit local pe server',
      relGitHubOnly: 'Descărcare GitHub (sincronizare în curs)',
      relUnknown: 'Informațiile release nu sunt disponibile',
      relDownloadLocal: '⬇ Descarcă PKG (Pentru Self-Hosted)',
      relDownloadBranded: '⬇ Descarcă PKG (Special pentru acest server)',
      relDownloadGH: 'Descarcă de pe GitHub',
      relNotes: 'Note de versiune',
      relUpdated: 'Verificat',
      yourServer: 'Adresa Serverului tău',
      copy: 'Copiază',
      copied: 'Copiat!',
      zoomHint: 'Click pe imagine pentru mărire',
      ctaKicker: 'PRIMA DATĂ AICI? · PS4 + GoldHEN',
      ctaTitle: 'Instalează Playarr în 5 pași vizuali',
      ctaBody: 'Citește manualul ilustrat (6 limbi) și descarcă ultimul PKG Playarr înainte să te conectezi.',
      ctaBtn: 'Deschide Ghidul & Descarcă PKG →',
      ctaLatest: 'Ultima versiune:',
      steps: [
        {
          tag: 'Server',
          title: 'Instalare Playarr Server (Docker)',
          desc: 'Pornește serverul pe NAS sau PC cu Docker Compose și conectează folderul cu jocurile `.pkg`.',
          bullets: [
            'Montează folderul de jocuri ca `/packages:ro` și folderul persistent `/data`.',
            'Expune portul `3000:8099` ca PS4-ul să îl poată accesa în rețea.',
            'Rulează `docker compose up -d` și așteaptă câteva secunde.'
          ],
          img: '/guide/step1-server.jpg',
          codeTitle: 'Exemplu minim compose.yaml',
          code: `services:\n  playarr:\n    image: ghcr.io/matrixn/ps4-games-server:latest\n    ports: ["3000:8099"]\n    environment:\n      PS4_PUBLIC_URL: "http://192.168.0.10:3000"\n    volumes:\n      - /cale/catre/jocuri:/packages:ro\n      - ./data:/data\n    restart: unless-stopped`
        },
        {
          tag: 'Admin',
          title: 'Creare cont Administrator',
          desc: 'Deschide linkul de configurare afișat în log-urile containerului pentru a crea primul cont de admin.',
          bullets: [
            'Rulează `docker logs playarr` și copiază linkul `/setup?token=...`.',
            'Alege username, email de administrator și o parolă sigură (min. 12 caractere).',
            'Loghează-te și pornește prima scanare a bibliotecii.'
          ],
          img: '/guide/step2-admin.jpg'
        },
        {
          tag: 'Stick USB',
          title: 'Descarcă PKG-ul și copiază pe USB',
          desc: 'Descarcă ultimul `PS4Game_installer-*.pkg` din cardul de sus și copiază-l direct pe rădăcina stick-ului USB.',
          bullets: [
            'Formatează stick-ul USB ca **exFAT** sau **FAT32**.',
            'Copiază fișierul `.pkg` direct în **rădăcină** (nu într-un subfolder).',
            'Scoate stick-ul USB în siguranță din calculator.'
          ],
          img: '/guide/step3-usb.jpg'
        },
        {
          tag: 'GoldHEN',
          title: 'Instalare pe PS4 cu GoldHEN',
          desc: 'Introdu stick-ul USB în consola PS4 cu jailbreak și instalează Playarr din Package Installer.',
          bullets: [
            'Asigură-te că **GoldHEN** este activ pe PS4 (țintă testată: FW 11.00).',
            'Intră în **GoldHEN → Debug Settings → Package Installer**.',
            'Selectează `PS4Game_installer-*.pkg` și apasă **X** pentru instalare.'
          ],
          img: '/guide/step4-goldhen.jpg'
        },
        {
          tag: 'Conectare',
          title: 'Conectare la URL-ul Serverului',
          desc: 'Deschide aplicația **Playarr** pe PS4 și conectează-te manual cu adresa serverului sau prin căutare locală.',
          bullets: [
            'Intră în **Settings → Server** în aplicația Playarr de pe PS4.',
            'Varianta A: Introdu manual adresa URL a serverului (afișată mai sus).',
            'Varianta B: Apasă **Scan LAN / Auto-Discover** ca să găsească serverul automat.'
          ],
          img: '/guide/step5-connect.jpg'
        }
      ]
    },
    es: {
      badge: 'Guía PS4 11.00 + GoldHEN',
      title: 'Instala Playarr en 5 pasos sencillos',
      subtitle: 'Guía visual rápida: despliega el servidor, crea el administrador, instala el PKG en PS4 con GoldHEN y conéctate automáticamente.',
      backLogin: '← Volver a Iniciar sesión',
      registerBtn: 'Registrarse',
      ctaBottomTitle: '¿Listo para empezar?',
      ctaBottomSub: 'Abre la app web de Playarr para iniciar sesión, crear una cuenta y vincular tu consola PS4.',
      signInNow: 'Iniciar sesión →',
      registerNow: 'Crear cuenta →',
      autoTag: 'Detectado por IP',
      relTitle: 'Último PKG del cliente PS4',
      relLoading: 'Comprobando la última versión en GitHub…',
      relMirrored: 'Listo en este servidor',
      relGitHubOnly: 'Descarga desde GitHub',
      relUnknown: 'Información no disponible',
      relDownloadLocal: '⬇ Descargar PKG (Para Self-Hosted)',
      relDownloadBranded: '⬇ Descargar PKG (Hecho para este servidor)',
      relDownloadGH: 'Descargar de GitHub',
      relNotes: 'Notas de la versión',
      relUpdated: 'Comprobado',
      yourServer: 'URL de tu servidor',
      copy: 'Copiar',
      copied: '¡Copiado!',
      zoomHint: 'Haz clic para ampliar',
      ctaKicker: '¿PRIMERA VEZ? · PS4 + GoldHEN',
      ctaTitle: 'Configura Playarr en 5 pasos visuales',
      ctaBody: 'Lee la guía ilustrada (6 idiomas) y descarga el último PKG antes de iniciar sesión.',
      ctaBtn: 'Ver guía y descargar PKG →',
      ctaLatest: 'Última versión:',
      steps: [
        { tag: 'Servidor', title: 'Desplegar Playarr Server (Docker)', desc: 'Inicia Playarr en tu NAS o PC con Docker Compose y monta tu carpeta de juegos `.pkg`.', bullets: ['Monta tus juegos en `/packages:ro` y `/data` persistente.', 'Expón el puerto `3000:8099` en tu red local.', 'Ejecuta `docker compose up -d`.'], img: '/guide/step1-server.jpg', codeTitle: 'compose.yaml mínimo', code: `services:\n  playarr:\n    image: ghcr.io/matrixn/ps4-games-server:latest\n    ports: ["3000:8099"]\n    environment:\n      PS4_PUBLIC_URL: "http://192.168.0.10:3000"\n    volumes:\n      - /ruta/juegos:/packages:ro\n      - ./data:/data\n    restart: unless-stopped` },
        { tag: 'Admin', title: 'Crear cuenta de Administrador', desc: 'Abre la URL de configuración que aparece en los logs del contenedor.', bullets: ['Ejecuta `docker logs playarr` y abre `/setup?token=...`.', 'Elige usuario, correo de admin y contraseña segura (12+ caracteres).', 'Inicia sesión y lanza el primer escaneo.'], img: '/guide/step2-admin.jpg' },
        { tag: 'USB', title: 'Descargar PKG y copiar al USB', desc: 'Descarga `PS4Game_installer-*.pkg` arriba y cópialo a la raíz de un pendrive USB.', bullets: ['Formatea el USB como **exFAT** o **FAT32**.', 'Guarda el `.pkg` en la **raíz** (sin subcarpetas).', 'Expulsa el USB con seguridad.'], img: '/guide/step3-usb.jpg' },
        { tag: 'GoldHEN', title: 'Instalar en PS4 con GoldHEN', desc: 'Conecta el USB a tu PS4 con jailbreak e instala Playarr desde Package Installer.', bullets: ['Asegúrate de tener **GoldHEN** activo (FW 11.00).', 'Ve a **GoldHEN → Debug Settings → Package Installer**.', 'Elige `PS4Game_installer-*.pkg` y pulsa **X**.'], img: '/guide/step4-goldhen.jpg' },
        { tag: 'Conectar', title: 'Conectar al servidor Playarr', desc: 'Abre **Playarr** en PS4 e introduce la URL o usa la búsqueda en red local.', bullets: ['Entra en **Settings → Server**.', 'Opción A: Escribe tu URL del servidor manualmente.', 'Opción B: Pulsa **Scan LAN** para detectarlo automáticamente.'], img: '/guide/step5-connect.jpg' }
      ]
    },
    fr: {
      badge: 'Guide PS4 11.00 + GoldHEN',
      title: 'Installer Playarr en 5 étapes simples',
      subtitle: 'Guide visuel rapide : déployez le serveur, créez le compte admin, installez le PKG via GoldHEN et connectez votre PS4.',
      backLogin: '← Retour à la connexion',
      registerBtn: 'S’inscrire',
      ctaBottomTitle: 'Prêt à jouer ?',
      ctaBottomSub: 'Ouvrez l’application web Playarr pour vous connecter, créer un compte et associer votre PS4.',
      signInNow: 'Connexion →',
      registerNow: 'Créer un compte →',
      autoTag: 'Détecté via IP',
      relTitle: 'Dernier PKG client PS4',
      relLoading: 'Vérification de la dernière version GitHub…',
      relMirrored: 'Disponible sur ce serveur',
      relGitHubOnly: 'Téléchargement GitHub',
      relUnknown: 'Infos indisponibles',
      relDownloadLocal: '⬇ Télécharger PKG (Self-Hosted)',
      relDownloadBranded: '⬇ Télécharger PKG (Spécial pour ce serveur)',
      relDownloadGH: 'Télécharger sur GitHub',
      relNotes: 'Notes de version',
      relUpdated: 'Vérifié',
      yourServer: 'URL de votre serveur',
      copy: 'Copier',
      copied: 'Copié !',
      zoomHint: 'Cliquer pour agrandir',
      ctaKicker: 'PREMIÈRE VISITE ? · PS4 + GoldHEN',
      ctaTitle: 'Configurez Playarr en 5 étapes visuelles',
      ctaBody: 'Consultez le guide illustré (6 langues) et téléchargez le dernier PKG avant de vous connecter.',
      ctaBtn: 'Ouvrir le guide & PKG →',
      ctaLatest: 'Dernier client :',
      steps: [
        { tag: 'Serveur', title: 'Déployer Playarr Server (Docker)', desc: 'Lancez Playarr sur votre NAS ou PC via Docker Compose avec votre dossier `.pkg`.', bullets: ['Montez vos jeux sur `/packages:ro` et `/data`.', 'Exposez le port `3000:8099` sur votre réseau local.', 'Lancez `docker compose up -d`.'], img: '/guide/step1-server.jpg', codeTitle: 'compose.yaml minimal', code: `services:\n  playarr:\n    image: ghcr.io/matrixn/ps4-games-server:latest\n    ports: ["3000:8099"]\n    environment:\n      PS4_PUBLIC_URL: "http://192.168.0.10:3000"\n    volumes:\n      - /chemin/jeux:/packages:ro\n      - ./data:/data\n    restart: unless-stopped` },
        { tag: 'Admin', title: 'Créer le compte administrateur', desc: 'Ouvrez le lien d’installation affiché dans les logs du conteneur.', bullets: ['Exécutez `docker logs playarr` et ouvrez `/setup?token=...`.', 'Définissez identifiant, email admin et mot de passe (12+ caractères).', 'Connectez-vous et lancez le premier scan.'], img: '/guide/step2-admin.jpg' },
        { tag: 'Clé USB', title: 'Télécharger le PKG sur clé USB', desc: 'Téléchargez `PS4Game_installer-*.pkg` ci-dessus et copiez-le à la racine de la clé.', bullets: ['Formatez la clé USB en **exFAT** ou **FAT32**.', 'Placez le `.pkg` à la **racine** (sans sous-dossier).', 'Éjectez la clé en toute sécurité.'], img: '/guide/step3-usb.jpg' },
        { tag: 'GoldHEN', title: 'Installer sur PS4 avec GoldHEN', desc: 'Branchez la clé USB sur votre PS4 jailbreakée et installez Playarr.', bullets: ['Vérifiez que **GoldHEN** est actif (FW 11.00).', 'Ouvrez **GoldHEN → Debug Settings → Package Installer**.', 'Sélectionnez `PS4Game_installer-*.pkg` et appuyez sur **X**.'], img: '/guide/step4-goldhen.jpg' },
        { tag: 'Connexion', title: 'Connecter au serveur Playarr', desc: 'Lancez **Playarr** sur PS4 et saisissez l’URL ou utilisez le scan local.', bullets: ['Ouvrez **Settings → Server**.', 'Option A : Entrez l’URL de votre serveur.', 'Option B : Appuyez sur **Scan LAN** pour la découverte automatique.'], img: '/guide/step5-connect.jpg' }
      ]
    },
    de: {
      badge: 'PS4 11.00 + GoldHEN Anleitung',
      title: 'Playarr in 5 einfachen Schritten installieren',
      subtitle: 'Kurze visuelle Anleitung: Server starten, Admin-Konto anlegen, PKG über GoldHEN installieren und automatisch verbinden.',
      backLogin: '← Zurück zur Anmeldung',
      registerBtn: 'Registrieren',
      ctaBottomTitle: 'Bereit zum Start?',
      ctaBottomSub: 'Öffne die Playarr-Web-App, um dich anzumelden, ein Konto zu erstellen und deine PS4 zu verknüpfen.',
      signInNow: 'Anmelden →',
      registerNow: 'Konto erstellen →',
      autoTag: 'Per IP erkannt',
      relTitle: 'Aktuelles PS4-Client-PKG',
      relLoading: 'Prüfe neuestes GitHub-Release…',
      relMirrored: 'Lokal auf diesem Server bereit',
      relGitHubOnly: 'GitHub-Download',
      relUnknown: 'Release-Infos nicht verfügbar',
      relDownloadLocal: '⬇ PKG laden (Für Self-Hosted)',
      relDownloadBranded: '⬇ PKG laden (Speziell für diesen Server)',
      relDownloadGH: 'Von GitHub laden',
      relNotes: 'Release-Hinweise',
      relUpdated: 'Geprüft',
      yourServer: 'Deine Server-URL',
      copy: 'Kopieren',
      copied: 'Kopiert!',
      zoomHint: 'Zum Vergrößern klicken',
      ctaKicker: 'NEU HIER? · PS4 + GoldHEN',
      ctaTitle: 'Playarr in 5 visuellen Schritten einrichten',
      ctaBody: 'Lies die bebilderte Anleitung (6 Sprachen) und lade das aktuelle PKG vor dem Login herunter.',
      ctaBtn: 'Anleitung & PKG-Download →',
      ctaLatest: 'Aktueller Client:',
      steps: [
        { tag: 'Server', title: 'Playarr Server starten (Docker)', desc: 'Starte Playarr auf deinem NAS oder PC per Docker Compose und binde deinen `.pkg`-Ordner ein.', bullets: ['Binde Spiele unter `/packages:ro` und `/data` ein.', 'Gib Port `3000:8099` im lokalen Netzwerk frei.', 'Starte mit `docker compose up -d`.'], img: '/guide/step1-server.jpg', codeTitle: 'Minimale compose.yaml', code: `services:\n  playarr:\n    image: ghcr.io/matrixn/ps4-games-server:latest\n    ports: ["3000:8099"]\n    environment:\n      PS4_PUBLIC_URL: "http://192.168.0.10:3000"\n    volumes:\n      - /pfad/spiele:/packages:ro\n      - ./data:/data\n    restart: unless-stopped` },
        { tag: 'Admin', title: 'Admin-Konto erstellen', desc: 'Öffne den Setup-Link aus den Container-Logs im Browser.', bullets: ['Führe `docker logs playarr` aus und öffne `/setup?token=...`.', 'Wähle Benutzername, Admin-E-Mail und Passwort (12+ Zeichen).', 'Melde dich an und starte den ersten Scan.'], img: '/guide/step2-admin.jpg' },
        { tag: 'USB-Stick', title: 'PKG herunterladen & auf USB kopieren', desc: 'Lade `PS4Game_installer-*.pkg` oben herunter und kopiere es ins Stammverzeichnis.', bullets: ['Formatiere den USB-Stick mit **exFAT** oder **FAT32**.', 'Lege die `.pkg` direkt ins **Root-Verzeichnis**.', 'USB-Stick sicher auswerfen.'], img: '/guide/step3-usb.jpg' },
        { tag: 'GoldHEN', title: 'Auf PS4 mit GoldHEN installieren', desc: 'Stecke den USB-Stick in deine PS4 und installiere Playarr über den Package Installer.', bullets: ['Stelle sicher, dass **GoldHEN** aktiv ist (FW 11.00).', 'Öffne **GoldHEN → Debug Settings → Package Installer**.', 'Wähle `PS4Game_installer-*.pkg` und drücke **X**.'], img: '/guide/step4-goldhen.jpg' },
        { tag: 'Verbinden', title: 'Mit dem Playarr-Server verbinden', desc: 'Starte **Playarr** auf der PS4 und verbinde dich per URL oder LAN-Suche.', bullets: ['Gehe zu **Settings → Server**.', 'Option A: Server-URL manuell eingeben.', 'Option B: **Scan LAN** für automatische Erkennung drücken.'], img: '/guide/step5-connect.jpg' }
      ]
    },
    it: {
      badge: 'Guida PS4 11.00 + GoldHEN',
      title: 'Installa Playarr in 5 semplici passaggi',
      subtitle: 'Guida visiva rapida: avvia il server, crea l’account admin, installa il PKG con GoldHEN e connettiti in automatico.',
      backLogin: '← Torna al Login',
      registerBtn: 'Registrati',
      ctaBottomTitle: 'Pronto per iniziare?',
      ctaBottomSub: 'Apri la web app Playarr per accedere, creare un account e collegare la tua console PS4.',
      signInNow: 'Accedi →',
      registerNow: 'Crea account →',
      autoTag: 'Rilevato da IP',
      relTitle: 'Ultimo PKG client PS4',
      relLoading: 'Controllo ultimo release su GitHub…',
      relMirrored: 'Pronto su questo server',
      relGitHubOnly: 'Download da GitHub',
      relUnknown: 'Informazioni non disponibili',
      relDownloadLocal: '⬇ Scarica PKG (Per Self-Hosted)',
      relDownloadBranded: '⬇ Scarica PKG (Creato per questo server)',
      relDownloadGH: 'Scarica da GitHub',
      relNotes: 'Note di rilascio',
      relUpdated: 'Verificato',
      yourServer: 'URL del tuo server',
      copy: 'Copia',
      copied: 'Copiato!',
      zoomHint: 'Clicca per ingrandire',
      ctaKicker: 'PRIMA VOLTA? · PS4 + GoldHEN',
      ctaTitle: 'Configura Playarr in 5 passi visivi',
      ctaBody: 'Leggi la guida illustrata (6 lingue) e scarica l’ultimo PKG prima di accedere.',
      ctaBtn: 'Apri la guida e scarica PKG →',
      ctaLatest: 'Ultima versione:',
      steps: [
        { tag: 'Server', title: 'Avvia Playarr Server (Docker)', desc: 'Avvia Playarr sul tuo NAS o PC con Docker Compose montando la cartella `.pkg`.', bullets: ['Monta i giochi su `/packages:ro` e `/data`.', 'Esponi la porta `3000:8099` sulla rete locale.', 'Esegui `docker compose up -d`.'], img: '/guide/step1-server.jpg', codeTitle: 'compose.yaml minimo', code: `services:\n  playarr:\n    image: ghcr.io/matrixn/ps4-games-server:latest\n    ports: ["3000:8099"]\n    environment:\n      PS4_PUBLIC_URL: "http://192.168.0.10:3000"\n    volumes:\n      - /percorso/giochi:/packages:ro\n      - ./data:/data\n    restart: unless-stopped` },
        { tag: 'Admin', title: 'Crea account Amministratore', desc: 'Apri il link di configurazione stampato nei log del container.', bullets: ['Esegui `docker logs playarr` e apri `/setup?token=...`.', 'Scegli username, email admin e password sicura (12+ caratteri).', 'Accedi e avvia la prima scansione.'], img: '/guide/step2-admin.jpg' },
        { tag: 'Chiavetta USB', title: 'Scarica il PKG e copialo su USB', desc: 'Scarica `PS4Game_installer-*.pkg` qui sopra e copialo nella root della chiavetta.', bullets: ['Formatta la chiavetta in **exFAT** o **FAT32**.', 'Metti il `.pkg` nella **cartella principale** (no sottocartelle).', 'Rimuovi in sicurezza la chiavetta.'], img: '/guide/step3-usb.jpg' },
        { tag: 'GoldHEN', title: 'Installa su PS4 con GoldHEN', desc: 'Inserisci la chiavetta nella PS4 con jailbreak e installa Playarr.', bullets: ['Assicurati che **GoldHEN** sia attivo (FW 11.00).', 'Vai su **GoldHEN → Debug Settings → Package Installer**.', 'Seleziona `PS4Game_installer-*.pkg` e premi **X**.'], img: '/guide/step4-goldhen.jpg' },
        { tag: 'Connetti', title: 'Connetti al server Playarr', desc: 'Apri **Playarr** su PS4 e collegati con l’URL o la scansione locale.', bullets: ['Vai su **Settings → Server**.', 'Opzione A: Inserisci manualmente l’URL del server.', 'Opzione B: Premi **Scan LAN** per il rilevamento automatico.'], img: '/guide/step5-connect.jpg' }
      ]
    }
  };

  function h(tag, cls, text) {
    const node = document.createElement(tag);
    if (cls) node.className = cls;
    if (text !== undefined) node.textContent = text;
    return node;
  }

  function formatBytes(n) {
    if (!n || n <= 0) return '—';
    return (n / (1024 * 1024)).toFixed(1) + ' MB';
  }

  function renderRichText(target, text) {
    const parts = String(text).split(/(\*\*[^*]+\*\*|`[^`]+`)/g);
    for (const part of parts) {
      if (part.startsWith('**') && part.endsWith('**')) {
        target.append(h('strong', '', part.slice(2, -2)));
      } else if (part.startsWith('`') && part.endsWith('`')) {
        target.append(h('code', 'guide-code', part.slice(1, -1)));
      } else if (part) {
        target.append(document.createTextNode(part));
      }
    }
  }

  async function resolveGuideLang() {
    const qsLang = new URLSearchParams(location.search).get('lang');
    if (qsLang && I18N[qsLang]) return { lang: qsLang, detected: false, country: '' };
    const saved = localStorage.getItem('ps4_ui_lang') || localStorage.getItem('playarr_guide_lang');
    if (saved && I18N[saved]) return { lang: saved, detected: false, country: '' };
    try {
      const r = await fetch('/api/v1/guide/lang', { cache: 'no-store' });
      if (r.ok) {
        const d = await r.json();
        if (d.lang && I18N[d.lang]) {
          return { lang: d.lang, detected: d.source === 'ip' || d.source === 'cf' || d.source === 'header', country: d.country || '' };
        }
      }
    } catch {}
    return { lang: 'en', detected: false, country: '' };
  }

  function openLightbox(src, title) {
    const dlg = h('dialog', 'guide-lightbox');
    const bar = h('div', 'guide-lightbox-bar');
    bar.append(h('span', '', title));
    const close = h('button', 'icon-btn', '✕');
    close.onclick = () => dlg.close();
    bar.append(close);
    const img = document.createElement('img');
    img.src = src;
    img.alt = title;
    dlg.append(bar, img);
    dlg.onclick = e => { if (e.target === dlg) dlg.close(); };
    dlg.onclose = () => dlg.remove();
    document.body.append(dlg);
    dlg.showModal();
  }

  window.playarrBuildLoginCTA = async function playarrBuildLoginCTA() {
    const langInfo = await resolveGuideLang();
    const tr = I18N[langInfo.lang] || I18N.en;

    const card = h('aside', 'guide-cta-card');
    const glowBadge = h('div', 'guide-cta-kicker');
    glowBadge.append(h('span', 'guide-pulse-dot'), h('span', '', tr.ctaKicker));

    const title = h('h2', 'guide-cta-title', tr.ctaTitle);
    const body = h('p', 'guide-cta-body', tr.ctaBody);

    // Mini fan preview of the PS4 visual guide steps
    const fan = h('div', 'guide-cta-fan');
    for (const [src, cls] of [['/guide/step3-usb.jpg', 'fan-left'], ['/guide/step4-goldhen.jpg', 'fan-center'], ['/guide/step5-connect.jpg', 'fan-right']]) {
      const im = document.createElement('img');
      im.src = src; im.alt = ''; im.className = 'guide-fan-img ' + cls; im.loading = 'lazy';
      fan.append(im);
    }

    const relPill = h('div', 'guide-cta-rel');
    relPill.append(h('span', '', tr.ctaLatest + ' '), h('strong', '', 'checking…'));

    const btn = h('a', 'guide-cta-btn', tr.ctaBtn);
    btn.href = '/guide?lang=' + encodeURIComponent(langInfo.lang);

    const flags = h('div', 'guide-cta-flags');
    for (const [code, label] of LANG_META) {
      const a = h('a', 'guide-flag-mini' + (code === langInfo.lang ? ' active' : ''));
      a.href = '/guide?lang=' + code;
      a.title = label;
      a.innerHTML = FLAGS[code];
      flags.append(a);
    }

    card.append(glowBadge, title, body, fan, relPill, btn, flags);

    fetch('/api/v1/client/release', { cache: 'no-store' }).then(r => r.ok ? r.json() : null).then(d => {
      if (!d) return;
      const st = relPill.querySelector('strong');
      if (d.tag) {
        st.textContent = d.tag + (d.local_ready ? ' · Ready' : '');
      } else {
        st.textContent = 'GitHub Latest';
      }
    }).catch(() => {});

    return card;
  };

  window.playarrGuidePage = async function playarrGuidePage() {
    document.body.classList.add('auth-screen', 'guide-screen');
    const heading = document.querySelector('#heading');
    const content = document.querySelector('#content');
    if (heading) heading.textContent = '';

    let langInfo = await resolveGuideLang();
    let releaseData = null;

    const root = h('div', 'guide-shell');
    content.replaceChildren(root);

    function draw() {
      const tr = I18N[langInfo.lang] || I18N.en;
      root.replaceChildren();

      const srvURL = (releaseData && releaseData.server_url) ? releaseData.server_url : location.origin;

      // Top bar with Back / Register links & Flag language switcher
      const top = h('div', 'guide-topbar');
      const navGroup = h('div', 'guide-nav-group');
      const back = h('a', 'guide-back-btn', tr.backLogin);
      back.href = srvURL + '/login';
      const regTop = h('a', 'guide-back-btn guide-reg-btn', tr.registerBtn);
      regTop.href = srvURL + '/login?tab=register';
      navGroup.append(back, regTop);

      const langWrap = h('div', 'guide-lang-wrap');
      if (langInfo.detected) {
        langWrap.append(h('span', 'guide-auto-pill', tr.autoTag + (langInfo.country ? ' · ' + langInfo.country : '')));
      }
      const switcher = h('div', 'guide-lang-switcher');
      for (const [code, label] of LANG_META) {
        const b = h('button', 'guide-flag-btn' + (code === langInfo.lang ? ' active' : ''));
        b.type = 'button';
        b.title = label;
        b.innerHTML = FLAGS[code] + `<span>${code.toUpperCase()}</span>`;
        b.onclick = () => {
          localStorage.setItem('playarr_guide_lang', code);
          localStorage.setItem('ps4_ui_lang', code);
          langInfo = { lang: code, detected: false, country: '' };
          const url = new URL(location.href);
          url.searchParams.set('lang', code);
          history.replaceState(null, '', url.toString());
          draw();
        };
        switcher.append(b);
      }
      langWrap.append(switcher);
      top.append(navGroup, langWrap);

      // Hero section
      const hero = h('section', 'guide-hero');
      const badge = h('div', 'guide-hero-badge');
      badge.append(h('span', 'guide-pulse-dot'), h('span', '', tr.badge));
      hero.append(badge, h('h1', 'guide-hero-title', tr.title), h('p', 'guide-hero-sub', tr.subtitle));

      // Live GitHub Release & Server URL card
      const relCard = h('section', 'guide-release-card');
      const relLeft = h('div', 'guide-rel-info');
      relLeft.append(h('div', 'guide-rel-kicker', tr.relTitle));

      if (!releaseData) {
        relLeft.append(h('div', 'guide-rel-main', tr.relLoading));
      } else {
        const mainLine = h('div', 'guide-rel-main');
        mainLine.append(h('span', 'guide-rel-tag', releaseData.tag || '—'));
        if (releaseData.local_ready) {
          mainLine.append(h('span', 'save-badge synced', tr.relMirrored));
        } else if (releaseData.github_download_url) {
          mainLine.append(h('span', 'save-badge warn', tr.relGitHubOnly));
        } else {
          mainLine.append(h('span', 'save-badge none', tr.relUnknown));
        }
        relLeft.append(mainLine);

        const metaParts = [];
        if (releaseData.asset_name) metaParts.push(releaseData.asset_name);
        if (releaseData.local_size || releaseData.asset_size) metaParts.push(formatBytes(releaseData.local_size || releaseData.asset_size));
        if (releaseData.published_at) metaParts.push(releaseData.published_at.slice(0, 10));
        if (releaseData.checked_at) metaParts.push(`${tr.relUpdated}: ${releaseData.checked_at.replace('T', ' ').slice(0, 16)} UTC`);
        if (metaParts.length) relLeft.append(h('div', 'guide-rel-meta', metaParts.join(' · ')));

        if (releaseData.notes) {
          const det = h('details', 'guide-rel-notes');
          det.append(h('summary', '', tr.relNotes));
          det.append(h('pre', '', releaseData.notes));
          relLeft.append(det);
        }
      }

      const relRight = h('div', 'guide-rel-actions');
      if (releaseData && releaseData.local_ready && releaseData.local_download_url) {
        const dl = h('a', 'guide-dl-btn primary', tr.relDownloadLocal);
        dl.href = releaseData.local_download_url;
        relRight.append(dl);
      }
      if (releaseData && releaseData.branded_local_ready && releaseData.branded_download_url) {
        const bdl = h('a', 'guide-dl-btn secondary', tr.relDownloadBranded || '⬇ Download PKG (Pre-configured for this server)');
        bdl.href = releaseData.branded_download_url;
        relRight.append(bdl);
      }
      if (releaseData && releaseData.github_download_url) {
        const gh = h('a', 'guide-dl-btn secondary', tr.relDownloadGH);
        gh.href = releaseData.github_download_url;
        gh.target = '_blank'; gh.rel = 'noopener noreferrer';
        relRight.append(gh);
      } else if (releaseData && releaseData.release_url) {
        const gh = h('a', 'guide-dl-btn secondary', tr.relDownloadGH);
        gh.href = releaseData.release_url;
        gh.target = '_blank'; gh.rel = 'noopener noreferrer';
        relRight.append(gh);
      }

      const urlBox = h('div', 'guide-url-box');
      urlBox.append(h('span', 'guide-url-lbl', tr.yourServer));
      const urlRow = h('div', 'guide-url-row');
      const urlLink = h('a', 'guide-url-link', srvURL);
      urlLink.href = srvURL + '/login';
      urlRow.append(urlLink);
      const cpBtn = h('button', 'icon-btn', tr.copy);
      cpBtn.type = 'button';
      cpBtn.onclick = async () => {
        try { await navigator.clipboard.writeText(srvURL); cpBtn.textContent = tr.copied; setTimeout(() => { cpBtn.textContent = tr.copy; }, 1600); } catch {}
      };
      urlRow.append(cpBtn);
      urlBox.append(urlRow);
      relRight.append(urlBox);

      relCard.append(relLeft, relRight);

      // 5 Visual Step Cards
      const stepsGrid = h('div', 'guide-steps');
      tr.steps.forEach((st, idx) => {
        const stepCard = h('article', 'guide-step-card' + (idx % 2 === 1 ? ' reverse' : ''));
        const media = h('div', 'guide-step-media');
        const img = document.createElement('img');
        img.src = st.img;
        img.alt = st.title;
        img.loading = idx < 2 ? 'eager' : 'lazy';
        media.onclick = () => openLightbox(st.img, `${idx + 1}. ${st.title}`);
        media.append(img, h('span', 'guide-zoom-hint', tr.zoomHint));

        const info = h('div', 'guide-step-info');
        const head = h('div', 'guide-step-head');
        head.append(h('span', 'guide-step-num', String(idx + 1).padStart(2, '0')), h('span', 'guide-step-tag', st.tag));
        info.append(head, h('h2', '', st.title), h('p', 'guide-step-desc', st.desc));

        const ul = h('ul', 'guide-step-list');
        for (const bl of st.bullets) {
          const li = h('li');
          renderRichText(li, bl);
          ul.append(li);
        }
        info.append(ul);

        if (st.code) {
          const cb = h('div', 'guide-code-block');
          const ch = h('div', 'guide-code-head');
          ch.append(h('span', '', st.codeTitle || 'compose.yaml'));
          const cBtn = h('button', 'icon-btn', tr.copy);
          cBtn.type = 'button';
          cBtn.onclick = async () => {
            try { await navigator.clipboard.writeText(st.code); cBtn.textContent = tr.copied; setTimeout(() => { cBtn.textContent = tr.copy; }, 1600); } catch {}
          };
          ch.append(cBtn);
          const pre = h('pre', '', st.code);
          cb.append(ch, pre);
          info.append(cb);
        }

        stepCard.append(media, info);
        stepsGrid.append(stepCard);
      });

      // Bottom CTA card linking directly to Public URL (Login & Register)
      const footCard = h('section', 'guide-bottom-cta');
      const footText = h('div', 'guide-bottom-text');
      footText.append(h('h2', '', tr.ctaBottomTitle), h('p', '', tr.ctaBottomSub));
      const pubAnchor = h('a', 'guide-bottom-url', srvURL + '/login');
      pubAnchor.href = srvURL + '/login';
      footText.append(pubAnchor);
      const footBtns = h('div', 'guide-bottom-btns');
      const fLogin = h('a', 'guide-dl-btn primary', tr.signInNow);
      fLogin.href = srvURL + '/login';
      const fReg = h('a', 'guide-dl-btn secondary', tr.registerNow);
      fReg.href = srvURL + '/login?tab=register';
      footBtns.append(fLogin, fReg);
      footCard.append(footText, footBtns);

      root.append(top, hero, relCard, stepsGrid, footCard);
    }

    draw();
    try {
      const r = await fetch('/api/v1/client/release', { cache: 'no-store' });
      if (r.ok) releaseData = await r.json();
    } catch {}
    draw();
  };
})();

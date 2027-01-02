// SPDX-License-Identifier: GPL-2.0-only
'use strict';

(function () {
  // Crisp inline vector SVG flags matching /guide (zero blur at any DPI, zero external request).
  const SVG_FLAGS = {
    en: '<svg viewBox="0 0 24 16" aria-hidden="true"><rect width="24" height="16" fill="#012169"/><path d="M0,0 L24,16 M24,0 L0,16" stroke="#fff" stroke-width="3"/><path d="M0,0 L24,16 M24,0 L0,16" stroke="#C8102E" stroke-width="1.6"/><path d="M12,0 V16 M0,8 H24" stroke="#fff" stroke-width="4.5"/><path d="M12,0 V16 M0,8 H24" stroke="#C8102E" stroke-width="2.6"/></svg>',
    ro: '<svg viewBox="0 0 24 16" aria-hidden="true"><rect width="8" height="16" fill="#002B7F"/><rect x="8" width="8" height="16" fill="#FCD116"/><rect x="16" width="8" height="16" fill="#CE1126"/></svg>',
    es: '<svg viewBox="0 0 24 16" aria-hidden="true"><rect width="24" height="16" fill="#AA151B"/><rect y="4" width="24" height="8" fill="#F1BF00"/></svg>',
    fr: '<svg viewBox="0 0 24 16" aria-hidden="true"><rect width="8" height="16" fill="#0055A4"/><rect x="8" width="8" height="16" fill="#fff"/><rect x="16" width="8" height="16" fill="#EF4135"/></svg>',
    de: '<svg viewBox="0 0 24 16" aria-hidden="true"><rect width="24" height="5.34" fill="#000"/><rect y="5.33" width="24" height="5.34" fill="#DD0000"/><rect y="10.66" width="24" height="5.34" fill="#FFCE00"/></svg>',
    it: '<svg viewBox="0 0 24 16" aria-hidden="true"><rect width="8" height="16" fill="#009246"/><rect x="8" width="8" height="16" fill="#fff"/><rect x="16" width="8" height="16" fill="#CE2B37"/></svg>'
  };

  const LANGS = [
    { code: 'en', label: 'English' },
    { code: 'ro', label: 'Română' },
    { code: 'es', label: 'Español' },
    { code: 'fr', label: 'Français' },
    { code: 'de', label: 'Deutsch' },
    { code: 'it', label: 'Italiano' }
  ];

  const DICT = {
    en: {
      'nav.games': 'Games', 'nav.tags': 'Tags & Filters', 'nav.videos': 'Video Cache', 'nav.feeds': 'Feeds',
      'nav.consoles': 'Installed Games', 'nav.saves': 'Save Backups', 'nav.activate': 'Activate Console',
      'nav.folders': 'Folders', 'nav.storage': 'Storage', 'nav.scanning': 'Scanning', 'nav.metadata': 'Metadata', 'nav.general': 'General',
      'nav.status': 'Status', 'nav.tasks': 'Tasks', 'nav.audit': 'Audit', 'nav.clients': 'Clients',
      'nav.analytics': 'Analytics', 'nav.downloads': 'Downloads', 'nav.logs': 'Logs', 'nav.users': 'Users',
      'search.placeholder': 'Search games, Title IDs, Content IDs…',
      'footer.guide': 'Setup Guide', 'footer.contact': 'Contact', 'footer.online': 'online',
      'login.tab_login': 'Sign In', 'login.tab_register': 'Register',
      'login.subtitle': 'Sign in to access your game library, consoles & save backups.',
      'login.user_label': 'Username or email', 'login.admin_label': 'Administrator username',
      'login.password': 'Password', 'login.submit': 'Sign In',
      'login.reg_name': 'Display name', 'login.reg_email': 'Email address',
      'login.reg_pass': 'Password (min 12 chars)', 'login.reg_invite': 'Invite code (optional)',
      'login.reg_submit': 'Create Account', 'login.or_google': 'or continue with Google',
      'login.google_in': 'Login with Google', 'login.google_reg': 'Register with Google',
      'login.google_hint': 'New Google accounts are created automatically on first sign-in.',
      'login.forgot_activate': 'Forgot to activate your account?',
      'login.contact_cta': 'Suggestions or bugs? Contact us', 'login.captcha_placeholder': 'Answer',
      'contact.page_title': 'Contact Playarr', 'contact.heading': 'Want to get involved?',
      'contact.subtitle': 'Do you have suggestions? Found a bug? Use GitHub or leave us a message — it goes straight to the administrator email.',
      'contact.gh_server': 'GitHub Server Issues →', 'contact.gh_client': 'GitHub PS4 Client Issues →',
      'contact.topic': 'Topic', 'contact.topic_suggestion': 'Suggestion / Feature Idea',
      'contact.topic_bug': 'Bug Report', 'contact.topic_involved': 'Want to Get Involved',
      'contact.topic_other': 'Other Message', 'contact.name': 'Your name (optional)',
      'contact.email': 'Your email (optional, for a reply)', 'contact.message': 'Message',
      'contact.message_ph': 'Tell us your idea, bug steps, or how you would like to contribute...',
      'contact.send': 'Send Message', 'contact.sent_ok': 'Thank you! Your message has been sent to the administrator.',
      'contact.back': '← Back to Playarr', 'recovery.back': '← Back to Login'
    },
    ro: {
      'nav.games': 'Jocuri', 'nav.tags': 'Etichete & Filtre', 'nav.videos': 'Cache Video', 'nav.feeds': 'Feed-uri',
      'nav.consoles': 'Jocuri Instalate', 'nav.saves': 'Backup Salvări', 'nav.activate': 'Activează Consola',
      'nav.folders': 'Foldere', 'nav.storage': 'Stocare', 'nav.scanning': 'Scanare', 'nav.metadata': 'Metadate', 'nav.general': 'General',
      'nav.status': 'Status', 'nav.tasks': 'Sarcini', 'nav.audit': 'Audit', 'nav.clients': 'Clienți',
      'nav.analytics': 'Analitice', 'nav.downloads': 'Descărcări', 'nav.logs': 'Jurnale', 'nav.users': 'Utilizatori',
      'search.placeholder': 'Caută jocuri, Title ID, Content ID…',
      'footer.guide': 'Ghid Instalare', 'footer.contact': 'Contact', 'footer.online': 'online',
      'login.tab_login': 'Autentificare', 'login.tab_register': 'Înregistrare',
      'login.subtitle': 'Conectează-te pentru a accesa biblioteca, consolele și backup-ul salvărilor.',
      'login.user_label': 'Utilizator sau email', 'login.admin_label': 'Utilizator administrator',
      'login.password': 'Parolă', 'login.submit': 'Intră în cont',
      'login.reg_name': 'Nume afișat', 'login.reg_email': 'Adresă de email',
      'login.reg_pass': 'Parolă (min 12 caractere)', 'login.reg_invite': 'Cod de invitație (opțional)',
      'login.reg_submit': 'Creează cont', 'login.or_google': 'sau continuă cu Google',
      'login.google_in': 'Intră cu Google', 'login.google_reg': 'Cont nou cu Google',
      'login.google_hint': 'Conturile noi cu Google se creează automat la prima autentificare.',
      'login.forgot_activate': 'Ai uitat să activezi contul?',
      'login.contact_cta': 'Sugestii sau bug-uri? Contactează-ne', 'login.captcha_placeholder': 'Răspuns',
      'contact.page_title': 'Contact Playarr', 'contact.heading': 'Vrei să te implici?',
      'contact.subtitle': 'Ai sugestii sau ai găsit un bug? Folosește GitHub sau lasă-ne un mesaj — ajunge direct pe emailul administratorului.',
      'contact.gh_server': 'GitHub Server Issues →', 'contact.gh_client': 'GitHub PS4 Client Issues →',
      'contact.topic': 'Subiect', 'contact.topic_suggestion': 'Sugestie / Idee nouă',
      'contact.topic_bug': 'Raportare Bug', 'contact.topic_involved': 'Vreau să mă implic',
      'contact.topic_other': 'Alt mesaj', 'contact.name': 'Numele tău (opțional)',
      'contact.email': 'Emailul tău (opțional, pentru răspuns)', 'contact.message': 'Mesaj',
      'contact.message_ph': 'Spune-ne ideea ta, pașii pentru a reproduce bug-ul sau cum vrei să contribui...',
      'contact.send': 'Trimite mesajul', 'contact.sent_ok': 'Mulțumim! Mesajul tău a fost trimis către administrator.',
      'contact.back': '← Înapoi la Playarr', 'recovery.back': '← Înapoi la Autentificare'
    },
    es: {
      'nav.games': 'Juegos', 'nav.tags': 'Etiquetas y Filtros', 'nav.videos': 'Caché de Video', 'nav.feeds': 'Feeds',
      'nav.consoles': 'Juegos Instalados', 'nav.saves': 'Copias de Guardado', 'nav.activate': 'Activar Consola',
      'nav.folders': 'Carpetas', 'nav.storage': 'Almacenamiento', 'nav.scanning': 'Escaneo', 'nav.metadata': 'Metadatos', 'nav.general': 'General',
      'nav.status': 'Estado', 'nav.tasks': 'Tareas', 'nav.audit': 'Auditoría', 'nav.clients': 'Clientes',
      'nav.analytics': 'Analíticas', 'nav.downloads': 'Descargas', 'nav.logs': 'Registros', 'nav.users': 'Usuarios',
      'search.placeholder': 'Buscar juegos, Title ID, Content ID…',
      'footer.guide': 'Guía de Instalación', 'footer.contact': 'Contacto', 'footer.online': 'en línea',
      'login.tab_login': 'Iniciar sesión', 'login.tab_register': 'Registrarse',
      'login.subtitle': 'Inicia sesión para acceder a tu biblioteca, consolas y copias de guardado.',
      'login.user_label': 'Usuario o correo', 'login.admin_label': 'Usuario administrador',
      'login.password': 'Contraseña', 'login.submit': 'Entrar',
      'login.reg_name': 'Nombre visible', 'login.reg_email': 'Correo electrónico',
      'login.reg_pass': 'Contraseña (mín. 12 caracteres)', 'login.reg_invite': 'Código de invitación (opcional)',
      'login.reg_submit': 'Crear cuenta', 'login.or_google': 'o continúa con Google',
      'login.google_in': 'Entrar con Google', 'login.google_reg': 'Registrarse con Google',
      'login.google_hint': 'Las nuevas cuentas de Google se crean automáticamente al iniciar sesión.',
      'login.forgot_activate': '¿Olvidaste activar tu cuenta?',
      'login.contact_cta': '¿Sugerencias o errores? Contáctanos', 'login.captcha_placeholder': 'Respuesta',
      'contact.page_title': 'Contactar Playarr', 'contact.heading': '¿Quieres participar?',
      'contact.subtitle': '¿Tienes sugerencias? ¿Encontraste un error? Usa GitHub o déjanos un mensaje: llega directamente al correo del administrador.',
      'contact.gh_server': 'GitHub Server Issues →', 'contact.gh_client': 'GitHub PS4 Client Issues →',
      'contact.topic': 'Tema', 'contact.topic_suggestion': 'Sugerencia / Idea',
      'contact.topic_bug': 'Reporte de error', 'contact.topic_involved': 'Quiero colaborar',
      'contact.topic_other': 'Otro mensaje', 'contact.name': 'Tu nombre (opcional)',
      'contact.email': 'Tu correo (opcional, para respuesta)', 'contact.message': 'Mensaje',
      'contact.message_ph': 'Cuéntanos tu idea, los pasos del error o cómo te gustaría contribuir...',
      'contact.send': 'Enviar mensaje', 'contact.sent_ok': '¡Gracias! Tu mensaje ha sido enviado al administrador.',
      'contact.back': '← Volver a Playarr', 'recovery.back': '← Volver al inicio de sesión'
    },
    fr: {
      'nav.games': 'Jeux', 'nav.tags': 'Tags & Filtres', 'nav.videos': 'Cache Vidéo', 'nav.feeds': 'Flux',
      'nav.consoles': 'Jeux Installés', 'nav.saves': 'Sauvegardes', 'nav.activate': 'Activer la Console',
      'nav.folders': 'Dossiers', 'nav.storage': 'Stockage', 'nav.scanning': 'Analyse', 'nav.metadata': 'Métadonnées', 'nav.general': 'Général',
      'nav.status': 'Statut', 'nav.tasks': 'Tâches', 'nav.audit': 'Audit', 'nav.clients': 'Clients',
      'nav.analytics': 'Statistiques', 'nav.downloads': 'Téléchargements', 'nav.logs': 'Journaux', 'nav.users': 'Utilisateurs',
      'search.placeholder': 'Rechercher des jeux, Title ID, Content ID…',
      'footer.guide': 'Guide d’installation', 'footer.contact': 'Contact', 'footer.online': 'en ligne',
      'login.tab_login': 'Connexion', 'login.tab_register': 'Inscription',
      'login.subtitle': 'Connectez-vous pour accéder à votre bibliothèque, vos consoles et vos sauvegardes.',
      'login.user_label': 'Utilisateur ou email', 'login.admin_label': 'Utilisateur administrateur',
      'login.password': 'Mot de passe', 'login.submit': 'Se connecter',
      'login.reg_name': 'Nom affiché', 'login.reg_email': 'Adresse email',
      'login.reg_pass': 'Mot de passe (min 12 car.)', 'login.reg_invite': 'Code d’invitation (optionnel)',
      'login.reg_submit': 'Créer un compte', 'login.or_google': 'ou continuer avec Google',
      'login.google_in': 'Connexion avec Google', 'login.google_reg': 'S’inscrire avec Google',
      'login.google_hint': 'Les nouveaux comptes Google sont créés automatiquement.',
      'login.forgot_activate': 'Vous avez oublié d’activer votre compte ?',
      'login.contact_cta': 'Suggestions ou bugs ? Contactez-nous', 'login.captcha_placeholder': 'Réponse',
      'contact.page_title': 'Contacter Playarr', 'contact.heading': 'Envie de participer ?',
      'contact.subtitle': 'Vous avez des suggestions ou un bug à signaler ? Utilisez GitHub ou laissez-nous un message — envoyé directement à l’administrateur.',
      'contact.gh_server': 'GitHub Server Issues →', 'contact.gh_client': 'GitHub PS4 Client Issues →',
      'contact.topic': 'Sujet', 'contact.topic_suggestion': 'Suggestion / Idée',
      'contact.topic_bug': 'Signaler un bug', 'contact.topic_involved': 'Je veux contribuer',
      'contact.topic_other': 'Autre message', 'contact.name': 'Votre nom (optionnel)',
      'contact.email': 'Votre email (optionnel, pour répondre)', 'contact.message': 'Message',
      'contact.message_ph': 'Décrivez votre idée, le bug rencontré ou comment vous souhaitez aider...',
      'contact.send': 'Envoyer le message', 'contact.sent_ok': 'Merci ! Votre message a bien été envoyé à l’administrateur.',
      'contact.back': '← Retour à Playarr', 'recovery.back': '← Retour à la connexion'
    },
    de: {
      'nav.games': 'Spiele', 'nav.tags': 'Tags & Filter', 'nav.videos': 'Video-Cache', 'nav.feeds': 'Feeds',
      'nav.consoles': 'Installierte Spiele', 'nav.saves': 'Speicherstände', 'nav.activate': 'Konsole aktivieren',
      'nav.folders': 'Ordner', 'nav.storage': 'Speicher', 'nav.scanning': 'Scannen', 'nav.metadata': 'Metadaten', 'nav.general': 'Allgemein',
      'nav.status': 'Status', 'nav.tasks': 'Aufgaben', 'nav.audit': 'Prüfung', 'nav.clients': 'Clients',
      'nav.analytics': 'Statistiken', 'nav.downloads': 'Downloads', 'nav.logs': 'Protokolle', 'nav.users': 'Benutzer',
      'search.placeholder': 'Spiele, Title IDs, Content IDs suchen…',
      'footer.guide': 'Installationsanleitung', 'footer.contact': 'Kontakt', 'footer.online': 'online',
      'login.tab_login': 'Anmelden', 'login.tab_register': 'Registrieren',
      'login.subtitle': 'Melde dich an, um auf Bibliothek, Konsolen und Backups zuzugreifen.',
      'login.user_label': 'Benutzername oder E-Mail', 'login.admin_label': 'Administrator-Benutzername',
      'login.password': 'Passwort', 'login.submit': 'Anmelden',
      'login.reg_name': 'Anzeigename', 'login.reg_email': 'E-Mail-Adresse',
      'login.reg_pass': 'Passwort (mind. 12 Zeichen)', 'login.reg_invite': 'Einladungscode (optional)',
      'login.reg_submit': 'Konto erstellen', 'login.or_google': 'oder weiter mit Google',
      'login.google_in': 'Mit Google anmelden', 'login.google_reg': 'Mit Google registrieren',
      'login.google_hint': 'Neue Google-Konten werden beim ersten Login automatisch erstellt.',
      'login.forgot_activate': 'Konto noch nicht aktiviert?',
      'login.contact_cta': 'Vorschläge oder Fehler? Kontaktiere uns', 'login.captcha_placeholder': 'Antwort',
      'contact.page_title': 'Playarr Kontakt', 'contact.heading': 'Möchtest du mitmachen?',
      'contact.subtitle': 'Hast du Vorschläge oder einen Bug gefunden? Nutze GitHub oder schreibe uns direkt eine Nachricht an den Administrator.',
      'contact.gh_server': 'GitHub Server Issues →', 'contact.gh_client': 'GitHub PS4 Client Issues →',
      'contact.topic': 'Thema', 'contact.topic_suggestion': 'Vorschlag / Idee',
      'contact.topic_bug': 'Fehler melden', 'contact.topic_involved': 'Ich möchte helfen',
      'contact.topic_other': 'Sonstige Nachricht', 'contact.name': 'Dein Name (optional)',
      'contact.email': 'Deine E-Mail (optional, für Antwort)', 'contact.message': 'Nachricht',
      'contact.message_ph': 'Beschreibe deine Idee, den Fehler oder wie du mitwirken möchtest...',
      'contact.send': 'Nachricht senden', 'contact.sent_ok': 'Danke! Deine Nachricht wurde an den Administrator gesendet.',
      'contact.back': '← Zurück zu Playarr', 'recovery.back': '← Zurück zum Login'
    },
    it: {
      'nav.games': 'Giochi', 'nav.tags': 'Tag & Filtri', 'nav.videos': 'Cache Video', 'nav.feeds': 'Feed',
      'nav.consoles': 'Giochi Installati', 'nav.saves': 'Backup Salvataggi', 'nav.activate': 'Attiva Console',
      'nav.folders': 'Cartelle', 'nav.storage': 'Archiviazione', 'nav.scanning': 'Scansione', 'nav.metadata': 'Metadati', 'nav.general': 'Generale',
      'nav.status': 'Stato', 'nav.tasks': 'Attività', 'nav.audit': 'Audit', 'nav.clients': 'Client',
      'nav.analytics': 'Statistiche', 'nav.downloads': 'Download', 'nav.logs': 'Log', 'nav.users': 'Utenti',
      'search.placeholder': 'Cerca giochi, Title ID, Content ID…',
      'footer.guide': 'Guida Installazione', 'footer.contact': 'Contatti', 'footer.online': 'online',
      'login.tab_login': 'Accedi', 'login.tab_register': 'Registrati',
      'login.subtitle': 'Accedi per gestire la tua libreria, console e backup dei salvataggi.',
      'login.user_label': 'Utente o email', 'login.admin_label': 'Utente amministratore',
      'login.password': 'Password', 'login.submit': 'Entra',
      'login.reg_name': 'Nome visualizzato', 'login.reg_email': 'Indirizzo email',
      'login.reg_pass': 'Password (min 12 caratteri)', 'login.reg_invite': 'Codice invito (opzionale)',
      'login.reg_submit': 'Crea account', 'login.or_google': 'oppure continua con Google',
      'login.google_in': 'Accedi con Google', 'login.google_reg': 'Registrati con Google',
      'login.google_hint': 'I nuovi account Google vengono creati automaticamente al primo accesso.',
      'login.forgot_activate': 'Hai dimenticato di attivare l’account?',
      'login.contact_cta': 'Suggerimenti o bug? Contattaci', 'login.captcha_placeholder': 'Risposta',
      'contact.page_title': 'Contatta Playarr', 'contact.heading': 'Vuoi partecipare?',
      'contact.subtitle': 'Hai suggerimenti o hai trovato un bug? Usa GitHub oppure lasciaci un messaggio — arriva direttamente all’amministratore.',
      'contact.gh_server': 'GitHub Server Issues →', 'contact.gh_client': 'GitHub PS4 Client Issues →',
      'contact.topic': 'Argomento', 'contact.topic_suggestion': 'Suggerimento / Idea',
      'contact.topic_bug': 'Segnalazione bug', 'contact.topic_involved': 'Voglio contribuire',
      'contact.topic_other': 'Altro messaggio', 'contact.name': 'Il tuo nome (opzionale)',
      'contact.email': 'La tua email (opzionale, per risposta)', 'contact.message': 'Messaggio',
      'contact.message_ph': 'Raccontaci la tua idea, i passaggi del bug o come vuoi aiutare...',
      'contact.send': 'Invia messaggio', 'contact.sent_ok': 'Grazie! Il tuo messaggio è stato inviato all’amministratore.',
      'contact.back': '← Torna a Playarr', 'recovery.back': '← Torna al login'
    }
  };

  // Exact-match UI phrases for Admin & App pages so switching languages translates every control cleanly.
  const PHRASES = {
    'SETTINGS': { ro: 'SETĂRI', es: 'AJUSTES', fr: 'PARAMÈTRES', de: 'EINSTELLUNGEN', it: 'IMPOSTAZIONI' },
    'SYSTEM': { ro: 'SISTEM', es: 'SISTEMA', fr: 'SYSTÈME', de: 'SYSTEM', it: 'SISTEMA' },
    'Package Folders': { ro: 'Foldere Pachete', es: 'Carpetas de Paquetes', fr: 'Dossiers de Paquets', de: 'Paketordner', it: 'Cartelle Pacchetti' },
    'Storage': { ro: 'Stocare', es: 'Almacenamiento', fr: 'Stockage', de: 'Speicher', it: 'Archiviazione' },
    'Internal Storage': { ro: 'Stocare Internă', es: 'Almacenamiento Interno', fr: 'Stockage Interne', de: 'Interner Speicher', it: 'Archiviazione Interna' },
    'Cloud Storage': { ro: 'Stocare Cloud', es: 'Almacenamiento en la Nube', fr: 'Stockage Cloud', de: 'Cloud-Speicher', it: 'Archiviazione Cloud' },
    'Storage Source Mode': { ro: 'Mod Sursă Stocare', es: 'Modo de Almacenamiento', fr: 'Mode de Stockage', de: 'Speichermodus', it: 'Modalità Archiviazione' },
    '+ Add Folder': { ro: '+ Adaugă Folder', es: '+ Añadir Carpeta', fr: '+ Ajouter Dossier', de: '+ Ordner hinzufügen', it: '+ Aggiungi Cartella' },
    '+ Add Cloud Source': { ro: '+ Adaugă Sursă Cloud', es: '+ Añadir Fuente Cloud', fr: '+ Ajouter Source Cloud', de: '+ Cloud-Quelle hinzufügen', it: '+ Aggiungi Fonte Cloud' },
    'Save Folders': { ro: 'Salvează Foldere', es: 'Guardar Carpetas', fr: 'Enregistrer Dossiers', de: 'Ordner speichern', it: 'Salva Cartelle' },
    'Save Cloud Sources': { ro: 'Salvează Sursele Cloud', es: 'Guardar Fuentes Cloud', fr: 'Enregistrer Sources Cloud', de: 'Cloud-Quellen speichern', it: 'Salva Fonti Cloud' },
    'Scan All Cloud Sources': { ro: 'Scanează Toate Sursele Cloud', es: 'Escanear Todas las Fuentes', fr: 'Analyser Toutes les Sources', de: 'Alle Cloud-Quellen scannen', it: 'Scansiona Tutte le Fonti' },
    'Install Notes': { ro: 'Note de Instalare', es: 'Notas de Instalación', fr: 'Notes d’Installation', de: 'Installationshinweise', it: 'Note di Installazione' },
    'Save Install Notes': { ro: 'Salvează Notele', es: 'Guardar Notas', fr: 'Enregistrer Notes', de: 'Hinweise speichern', it: 'Salva Note' },
    'Scanning Settings': { ro: 'Setări Scanare', es: 'Ajustes de Escaneo', fr: 'Paramètres d’Analyse', de: 'Scan-Einstellungen', it: 'Impostazioni Scansione' },
    'Metadata & IGDB': { ro: 'Metadate & IGDB', es: 'Metadatos e IGDB', fr: 'Métadonnées & IGDB', de: 'Metadaten & IGDB', it: 'Metadati e IGDB' },
    'General & UI Settings': { ro: 'Setări Generale & Interfață', es: 'Ajustes Generales e Interfaz', fr: 'Paramètres Généraux & Interface', de: 'Allgemeine Einstellungen', it: 'Impostazioni Generali e UI' },
    'System Status': { ro: 'Status Sistem', es: 'Estado del Sistema', fr: 'Statut du Système', de: 'Systemstatus', it: 'Stato Sistema' },
    'Tasks': { ro: 'Sarcini', es: 'Tareas', fr: 'Tâches', de: 'Aufgaben', it: 'Attività' },
    'Library Audit & PKG Health': { ro: 'Audit Bibliotecă & Sănătate PKG', es: 'Auditoría y Salud PKG', fr: 'Audit & Santé PKG', de: 'Bibliotheksprüfung & PKG', it: 'Audit Libreria e PKG' },
    'Connected Consoles & IPs': { ro: 'Console Conectate & IP-uri', es: 'Consolas Conectadas e IPs', fr: 'Consoles Connectées & IPs', de: 'Verbundene Konsolen & IPs', it: 'Console Connesse e IP' },
    'Analytics & World Map': { ro: 'Analitice & Hartă Mondială', es: 'Analíticas y Mapa Mundial', fr: 'Statistiques & Carte du Monde', de: 'Analysen & Weltkarte', it: 'Statistiche e Mappa' },
    'Global Download History': { ro: 'Istoric Global Descărcări', es: 'Historial Global de Descargas', fr: 'Historique Global des Téléchargements', de: 'Globaler Download-Verlauf', it: 'Cronologia Download' },
    'System Logs': { ro: 'Jurnale Sistem', es: 'Registros del Sistema', fr: 'Journaux Système', de: 'Systemprotokolle', it: 'Log di Sistema' },
    'Users & Administrators': { ro: 'Utilizatori & Administratori', es: 'Usuarios y Administradores', fr: 'Utilisateurs & Administrateurs', de: 'Benutzer & Administratoren', it: 'Utenti e Amministratori' },
    'Refresh': { ro: 'Reîmprospătează', es: 'Actualizar', fr: 'Actualiser', de: 'Aktualisieren', it: 'Aggiorna' },
    'Apply': { ro: 'Aplică', es: 'Aplicar', fr: 'Appliquer', de: 'Anwenden', it: 'Applica' },
    'Export CSV': { ro: 'Exportă CSV', es: 'Exportar CSV', fr: 'Exporter CSV', de: 'CSV exportieren', it: 'Esporta CSV' },
    'Retry Geo-IP': { ro: 'Reîncearcă Geo-IP', es: 'Reintentar Geo-IP', fr: 'Relancer Geo-IP', de: 'Geo-IP wiederholen', it: 'Riprova Geo-IP' },
    'Retry Missing Geo-IP': { ro: 'Reîncearcă Geo-IP lipsă', es: 'Reintentar Geo-IP faltante', fr: 'Relancer Geo-IP manquant', de: 'Fehlende Geo-IP prüfen', it: 'Riprova Geo-IP mancanti' },
    'Clear History': { ro: 'Golește istoricul', es: 'Borrar historial', fr: 'Effacer l’historique', de: 'Verlauf löschen', it: 'Cancella cronologia' },
    'Live refresh': { ro: 'Actualizare live', es: 'Actualización en vivo', fr: 'Actualisation auto', de: 'Live-Aktualisierung', it: 'Aggiornamento live' },
    'Grouped by User': { ro: 'Grupat după utilizator', es: 'Agrupado por usuario', fr: 'Groupé par utilisateur', de: 'Nach Benutzer gruppiert', it: 'Raggruppato per utente' },
    'Flat IP List': { ro: 'Listă simplă IP', es: 'Lista plana de IPs', fr: 'Liste IP simple', de: 'Einfache IP-Liste', it: 'Elenco IP semplice' },
    'All connections': { ro: 'Toate conexiunile', es: 'Todas las conexiones', fr: 'Toutes les connexions', de: 'Alle Verbindungen', it: 'Tutte le connessioni' },
    'Online now': { ro: 'Online acum', es: 'En línea ahora', fr: 'En ligne maintenant', de: 'Jetzt online', it: 'Online ora' },
    'PS4 App only': { ro: 'Doar aplicația PS4', es: 'Solo app PS4', fr: 'App PS4 uniquement', de: 'Nur PS4-App', it: 'Solo app PS4' },
    'Activated consoles': { ro: 'Console activate', es: 'Consolas activadas', fr: 'Consoles activées', de: 'Aktivierte Konsolen', it: 'Console attivate' },
    'Anonymous / No account': { ro: 'Anonim / Fără cont', es: 'Anónimo / Sin cuenta', fr: 'Anonyme / Sans compte', de: 'Anonym / Kein Konto', it: 'Anonimo / Senza account' },
    'Anonymous / No Account': { ro: 'Anonim / Fără Cont', es: 'Anónimo / Sin Cuenta', fr: 'Anonyme / Sans Compte', de: 'Anonym / Kein Konto', it: 'Anonimo / Senza Account' },
    'PKG / Game downloaders': { ro: 'Descărcători PKG / Jocuri', es: 'Descargadores PKG / Juegos', fr: 'Téléchargeurs PKG / Jeux', de: 'PKG- / Spiel-Downloader', it: 'Downloader PKG / Giochi' },
    'IP / Country': { ro: 'IP / Țară', es: 'IP / País', fr: 'IP / Pays', de: 'IP / Land', it: 'IP / Paese' },
    'IP / Location': { ro: 'IP / Locație', es: 'IP / Ubicación', fr: 'IP / Lieu', de: 'IP / Standort', it: 'IP / Posizione' },
    'User': { ro: 'Utilizator', es: 'Usuario', fr: 'Utilisateur', de: 'Benutzer', it: 'Utente' },
    'User / Console': { ro: 'Utilizator / Consolă', es: 'Usuario / Consola', fr: 'Utilisateur / Console', de: 'Benutzer / Konsole', it: 'Utente / Console' },
    'Status / Console': { ro: 'Status / Consolă', es: 'Estado / Consola', fr: 'Statut / Console', de: 'Status / Konsole', it: 'Stato / Console' },
    'Bandwidth / Speed': { ro: 'Trafic / Viteză', es: 'Ancho de banda / Velocidad', fr: 'Trafic / Vitesse', de: 'Traffic / Geschwindigkeit', it: 'Banda / Velocità' },
    'Downloaded Games': { ro: 'Jocuri Descărcate', es: 'Juegos Descargados', fr: 'Jeux Téléchargés', de: 'Heruntergeladene Spiele', it: 'Giochi Scaricati' },
    'Activity': { ro: 'Activitate', es: 'Actividad', fr: 'Activité', de: 'Aktivität', it: 'Attività' },
    'Seen': { ro: 'Văzut', es: 'Visto', fr: 'Vu', de: 'Gesehen', it: 'Visto' },
    'When': { ro: 'Când', es: 'Cuándo', fr: 'Quand', de: 'Wann', it: 'Quando' },
    'Game / Package': { ro: 'Joc / Pachet', es: 'Juego / Paquete', fr: 'Jeu / Paquet', de: 'Spiel / Paket', it: 'Gioco / Pacchetto' },
    'Size': { ro: 'Mărime', es: 'Tamaño', fr: 'Taille', de: 'Größe', it: 'Dimensione' },
    'Speed': { ro: 'Viteză', es: 'Velocidad', fr: 'Vitesse', de: 'Geschwindigkeit', it: 'Velocità' },
    'Status': { ro: 'Status', es: 'Estado', fr: 'Statut', de: 'Status', it: 'Stato' },
    'Country': { ro: 'Țară', es: 'País', fr: 'Pays', de: 'Land', it: 'Paese' },
    'Cities': { ro: 'Orașe', es: 'Ciudades', fr: 'Villes', de: 'Städte', it: 'Città' },
    'IPs': { ro: 'IP-uri', es: 'IPs', fr: 'IPs', de: 'IPs', it: 'IP' },
    'Downloads': { ro: 'Descărcări', es: 'Descargas', fr: 'Téléchargements', de: 'Downloads', it: 'Download' },
    'Traffic': { ro: 'Trafic', es: 'Tráfico', fr: 'Trafic', de: 'Traffic', it: 'Traffico' },
    'Traffic by Country': { ro: 'Trafic după Țară', es: 'Tráfico por País', fr: 'Trafic par Pays', de: 'Traffic nach Land', it: 'Traffico per Paese' },
    'PS4 Client Version Adoption': { ro: 'Adoptarea Versiunilor Client PS4', es: 'Adopción de Versiones PS4', fr: 'Adoption des Versions PS4', de: 'PS4-Versionsverteilung', it: 'Adozione Versioni PS4' },
    'Last 24 hours': { ro: 'Ultimele 24 ore', es: 'Últimas 24 horas', fr: '24 dernières heures', de: 'Letzte 24 Stunden', it: 'Ultime 24 ore' },
    'Last 7 days': { ro: 'Ultimele 7 zile', es: 'Últimos 7 días', fr: '7 derniers jours', de: 'Letzte 7 Tage', it: 'Ultimi 7 giorni' },
    'Last 30 days': { ro: 'Ultimele 30 zile', es: 'Últimos 30 días', fr: '30 derniers jours', de: 'Letzte 30 Tage', it: 'Ultimi 30 giorni' },
    'All time': { ro: 'Tot timpul', es: 'Todo el tiempo', fr: 'Tout', de: 'Gesamt', it: 'Sempre' },
    'All types': { ro: 'Toate tipurile', es: 'Todos los tipos', fr: 'Tous les types', de: 'Alle Typen', it: 'Tutti i tipi' },
    'Create User Account': { ro: 'Creează Cont Utilizator', es: 'Crear Cuenta de Usuario', fr: 'Créer un Compte', de: 'Benutzerkonto erstellen', it: 'Crea Account Utente' },
    'All Accounts': { ro: 'Toate Conturile', es: 'Todas las Cuentas', fr: 'Tous les Comptes', de: 'Alle Konten', it: 'Tutti gli Account' },
    'Invite Share Codes': { ro: 'Coduri de Invitație', es: 'Códigos de Invitación', fr: 'Codes d’Invitation', de: 'Einladungscodes', it: 'Codici Invito' },
    '+ Create User': { ro: '+ Creează Utilizator', es: '+ Crear Usuario', fr: '+ Créer Utilisateur', de: '+ Benutzer erstellen', it: '+ Crea Utente' },
    '+ Generate Code': { ro: '+ Generează Cod', es: '+ Generar Código', fr: '+ Générer Code', de: '+ Code erstellen', it: '+ Genera Codice' },
    'Copy': { ro: 'Copiază', es: 'Copiar', fr: 'Copier', de: 'Kopieren', it: 'Copia' },
    'Copy Code': { ro: 'Copiază Cod', es: 'Copiar Código', fr: 'Copier Code', de: 'Code kopieren', it: 'Copia Codice' },
    'Copy Link': { ro: 'Copiază Link', es: 'Copiar Enlace', fr: 'Copier Lien', de: 'Link kopieren', it: 'Copia Link' },
    'Delete': { ro: 'Șterge', es: 'Eliminar', fr: 'Supprimer', de: 'Löschen', it: 'Elimina' },
    'Reset Password': { ro: 'Resetează Parola', es: 'Restablecer Contraseña', fr: 'Réinitialiser le Mot de Passe', de: 'Passwort zurücksetzen', it: 'Reimposta Password' },
    'Security Settings': { ro: 'Setări Securitate', es: 'Ajustes de Seguridad', fr: 'Sécurité', de: 'Sicherheitseinstellungen', it: 'Impostazioni Sicurezza' },
    'Mark Verified': { ro: 'Marchează Verificat', es: 'Marcar Verificado', fr: 'Marquer Vérifié', de: 'Als verifiziert markieren', it: 'Segna Verificato' },
    'Provider': { ro: 'Furnizor', es: 'Proveedor', fr: 'Fournisseur', de: 'Anbieter', it: 'Provider' },
    'Role': { ro: 'Rol', es: 'Rol', fr: 'Rôle', de: 'Rolle', it: 'Ruolo' },
    'Consoles': { ro: 'Console', es: 'Consolas', fr: 'Consoles', de: 'Konsolen', it: 'Console' },
    'Actions': { ro: 'Acțiuni', es: 'Acciones', fr: 'Actions', de: 'Aktionen', it: 'Azioni' },
    'Code': { ro: 'Cod', es: 'Código', fr: 'Code', de: 'Code', it: 'Codice' },
    'Note': { ro: 'Notă', es: 'Nota', fr: 'Note', de: 'Notiz', it: 'Nota' },
    'Uses': { ro: 'Utilizări', es: 'Usos', fr: 'Utilisations', de: 'Nutzungen', it: 'Usi' },
    'Expires': { ro: 'Expiră', es: 'Expira', fr: 'Expire', de: 'Läuft ab', it: 'Scade' },
    'Completed': { ro: 'Finalizat', es: 'Completado', fr: 'Terminé', de: 'Abgeschlossen', it: 'Completato' },
    'Partial': { ro: 'Parțial', es: 'Parcial', fr: 'Partiel', de: 'Teilweise', it: 'Parziale' },
    'Activated': { ro: 'Activat', es: 'Activado', fr: 'Activé', de: 'Aktiviert', it: 'Attivato' },
    'Not activated': { ro: 'Neactivat', es: 'No activado', fr: 'Non activé', de: 'Nicht aktiviert', it: 'Non attivato' },
    'Anonymous': { ro: 'Anonim', es: 'Anónimo', fr: 'Anonyme', de: 'Anonym', it: 'Anonimo' },
    'Latest': { ro: 'Ultima', es: 'Última', fr: 'Dernière', de: 'Aktuell', it: 'Ultima' },
    'Outdated': { ro: 'Veche', es: 'Desactualizada', fr: 'Obsolète', de: 'Veraltet', it: 'Obsoleta' },
    'Save Email Settings': { ro: 'Salvează Setările Email', es: 'Guardar Ajustes Email', fr: 'Enregistrer Email', de: 'E-Mail-Einstellungen speichern', it: 'Salva Impostazioni Email' },
    'Preview Design': { ro: 'Previzualizează Design', es: 'Vista Previa', fr: 'Aperçu', de: 'Vorschau', it: 'Anteprima' },
    'Send Test Email': { ro: 'Trimite Email Test', es: 'Enviar Email Prueba', fr: 'Envoyer un Test', de: 'Test-E-Mail senden', it: 'Invia Email Test' },
    '💾 Save Changes': { ro: '💾 Salvează Modificările', es: '💾 Guardar Cambios', fr: '💾 Enregistrer', de: '💾 Änderungen speichern', it: '💾 Salva Modifiche' },
    'Changes apply to this settings page.': { ro: 'Modificările se aplică acestei pagini de setări.', es: 'Los cambios se aplican a esta página.', fr: 'Les modifications s’appliquent à cette page.', de: 'Änderungen gelten für diese Einstellungsseite.', it: 'Le modifiche si applicano a questa pagina.' },
    'unique IPs': { ro: 'IP-uri unice', es: 'IPs únicas', fr: 'IPs uniques', de: 'eindeutige IPs', it: 'IP unici' },
    'activated consoles': { ro: 'console activate', es: 'consolas activadas', fr: 'consoles activées', de: 'aktivierte Konsolen', it: 'console attivate' },
    'active downloads': { ro: 'descărcări active', es: 'descargas activas', fr: 'téléchargements actifs', de: 'aktive Downloads', it: 'download attivi' },
    'total bandwidth': { ro: 'trafic total', es: 'tráfico total', fr: 'trafic total', de: 'Gesamttraffic', it: 'traffico totale' },
    'anonymous IPs': { ro: 'IP-uri anonime', es: 'IPs anónimas', fr: 'IPs anonymes', de: 'anonyme IPs', it: 'IP anonimi' },
    'total accounts': { ro: 'conturi totale', es: 'cuentas totales', fr: 'comptes totaux', de: 'Konten gesamt', it: 'account totali' },
    'administrators': { ro: 'administratori', es: 'administradores', fr: 'administrateurs', de: 'Administratoren', it: 'amministratori' },
    'Google accounts': { ro: 'conturi Google', es: 'cuentas Google', fr: 'comptes Google', de: 'Google-Konten', it: 'account Google' },
    'linked consoles': { ro: 'console conectate', es: 'consolas vinculadas', fr: 'consoles liées', de: 'verknüpfte Konsolen', it: 'console collegate' },
    'downloads': { ro: 'descărcări', es: 'descargas', fr: 'téléchargements', de: 'Downloads', it: 'download' },
    'completed': { ro: 'finalizate', es: 'completadas', fr: 'terminés', de: 'abgeschlossen', it: 'completati' },
    'total volume': { ro: 'volum total', es: 'volumen total', fr: 'volume total', de: 'Gesamtvolumen', it: 'volume totale' },
    'peak speed': { ro: 'viteză maximă', es: 'velocidad máx.', fr: 'vitesse max', de: 'Spitzengeschw.', it: 'velocità max' },
    'countries': { ro: 'țări', es: 'países', fr: 'pays', de: 'Länder', it: 'paesi' },
    'active IPs': { ro: 'IP-uri active', es: 'IPs activas', fr: 'IPs actives', de: 'aktive IPs', it: 'IP attivi' },
    'Email Notifications (Gmail OAuth / SMTP)': { ro: 'Notificări Email (Gmail OAuth / SMTP)', es: 'Notificaciones Email (Gmail OAuth / SMTP)', fr: 'Notifications Email (Gmail OAuth / SMTP)', de: 'E-Mail-Benachrichtigungen (Gmail OAuth / SMTP)', it: 'Notifiche Email (Gmail OAuth / SMTP)' },
    'No invite codes generated yet.': { ro: 'Nu există încă coduri de invitație.', es: 'Aún no se han generado códigos.', fr: 'Aucun code d’invitation généré.', de: 'Noch keine Einladungscodes erstellt.', it: 'Nessun codice invito generato.' }
  };

  function isValid(code) {
    return Boolean(code && DICT[code]);
  }

  function setLang(code, manual) {
    if (!isValid(code)) return;
    localStorage.setItem('ps4_ui_lang', code);
    localStorage.setItem('playarr_guide_lang', code);
    if (manual) localStorage.setItem('ps4_ui_lang_manual', '1');
    document.documentElement.lang = code;
  }

  function getLang() {
    const q = new URLSearchParams(location.search).get('lang');
    if (isValid(q)) { setLang(q, true); return q; }
    const s1 = localStorage.getItem('ps4_ui_lang');
    if (isValid(s1)) return s1;
    const s2 = localStorage.getItem('playarr_guide_lang');
    if (isValid(s2)) { setLang(s2, false); return s2; }
    return 'en';
  }

  async function detectIfUnset() {
    const q = new URLSearchParams(location.search).get('lang');
    if (isValid(q)) { setLang(q, true); return q; }
    if (localStorage.getItem('ps4_ui_lang_manual') === '1' && isValid(localStorage.getItem('ps4_ui_lang'))) {
      return localStorage.getItem('ps4_ui_lang');
    }
    if (isValid(localStorage.getItem('ps4_ui_lang')) || isValid(localStorage.getItem('playarr_guide_lang'))) {
      return getLang();
    }
    try {
      const r = await fetch('/api/v1/guide/lang', { cache: 'no-store' });
      if (r.ok) {
        const d = await r.json();
        if (isValid(d.lang)) { setLang(d.lang, false); return d.lang; }
      }
    } catch {}
    return 'en';
  }

  function t(key, fallback) {
    const code = getLang();
    return (DICT[code] && DICT[code][key]) || DICT.en[key] || fallback || key;
  }

  function svgFlag(code) {
    const sp = document.createElement('span');
    sp.className = 'svg-flag';
    sp.innerHTML = SVG_FLAGS[code] || SVG_FLAGS.en;
    return sp;
  }

  function switchTo(code) {
    if (code === getLang()) return;
    setLang(code, true);
    const url = new URL(location.href);
    if (url.searchParams.has('lang')) {
      url.searchParams.set('lang', code);
      location.href = url.toString();
    } else {
      location.reload();
    }
  }

  // Public pages: horizontal flag + 2-letter code bar matching /guide identically.
  function buildPublicSwitcher() {
    const cur = getLang();
    const wrap = document.createElement('div');
    wrap.className = 'lang-switcher lang-switcher-floating lang-switcher-mounted';
    wrap.setAttribute('aria-label', 'Language selector');
    for (const item of LANGS) {
      const btn = document.createElement('button');
      btn.type = 'button';
      btn.className = 'lang-flag-btn' + (item.code === cur ? ' active' : '');
      btn.title = item.label;
      btn.append(svgFlag(item.code), document.createTextNode(item.code.toUpperCase()));
      btn.onclick = () => switchTo(item.code);
      wrap.append(btn);
    }
    return wrap;
  }

  // Logged-in / Admin top banner: compact dropdown matching the top banner color.
  function buildAdminDropdown() {
    const cur = getLang();
    const curItem = LANGS.find(x => x.code === cur) || LANGS[0];
    const wrap = document.createElement('div');
    wrap.className = 'lang-dropdown lang-switcher-mounted';

    const btn = document.createElement('button');
    btn.type = 'button';
    btn.className = 'lang-dd-btn';
    btn.title = 'Language: ' + curItem.label;
    btn.setAttribute('aria-haspopup', 'listbox');
    btn.setAttribute('aria-expanded', 'false');
    const chev = document.createElement('span');
    chev.className = 'lang-dd-chev';
    chev.textContent = '▾';
    btn.append(svgFlag(curItem.code), document.createTextNode(curItem.code.toUpperCase()), chev);

    const menu = document.createElement('div');
    menu.className = 'lang-dd-menu';
    menu.setAttribute('role', 'listbox');
    menu.hidden = true;

    for (const item of LANGS) {
      const opt = document.createElement('button');
      opt.type = 'button';
      opt.className = 'lang-dd-item' + (item.code === cur ? ' active' : '');
      const codeSp = document.createElement('span');
      codeSp.className = 'lang-dd-code';
      codeSp.textContent = item.code.toUpperCase();
      opt.append(svgFlag(item.code), document.createTextNode(item.label), codeSp);
      opt.onclick = () => { menu.hidden = true; btn.setAttribute('aria-expanded', 'false'); switchTo(item.code); };
      menu.append(opt);
    }

    btn.onclick = e => {
      e.stopPropagation();
      const open = menu.hidden;
      menu.hidden = !open;
      btn.setAttribute('aria-expanded', String(open));
    };
    document.addEventListener('click', e => {
      if (!wrap.contains(e.target)) {
        menu.hidden = true;
        btn.setAttribute('aria-expanded', 'false');
      }
    });

    wrap.append(btn, menu);
    return wrap;
  }

  function translateFooter() {
    const guideLink = document.querySelector('footer a[href="/guide"]');
    if (guideLink) guideLink.textContent = t('footer.guide', 'Setup Guide');
    const contactLink = document.querySelector('footer a[href="/contact"]');
    if (contactLink) contactLink.textContent = t('footer.contact', 'Contact');
  }

  function translateNodeText(el, lang) {
    if (el.closest('code, pre, .pkg-path, .lang-switcher-mounted')) return;
    if (el.children.length > 0) return;
    const raw = (el.textContent || '').trim();
    if (!raw || raw.length > 90) return;
    const entry = PHRASES[raw];
    if (entry && entry[lang]) el.textContent = entry[lang];
  }

  let obsTimer = null;
  function translateAdminDOM(lang) {
    if (!lang || lang === 'en') return;
    const nodes = document.querySelectorAll('h1, h2, h3, th, button, option, summary, .nav-group-label, .stat > span, .chip, .settings-toolbar-info, p.muted');
    for (const el of nodes) translateNodeText(el, lang);
  }

  function startObserver() {
    if (window._playarrI18nObs) return;
    const lang = getLang();
    if (lang === 'en') return;
    const target = document.querySelector('main') || document.body;
    const obs = new MutationObserver(() => {
      clearTimeout(obsTimer);
      obsTimer = setTimeout(() => translateAdminDOM(getLang()), 40);
    });
    obs.observe(target, { childList: true, subtree: true });
    window._playarrI18nObs = obs;
  }

  function mountSwitcher() {
    if (document.querySelector('.lang-switcher-mounted')) return;
    if (location.pathname === '/guide') return;
    const isAuth = document.body.classList.contains('auth-screen') ||
      ['/login', '/contact', '/recovery', '/confirm-code', '/verify', '/setup'].includes(location.pathname);
    if (isAuth) {
      document.body.append(buildPublicSwitcher());
    } else {
      const actions = document.querySelector('.top-actions');
      if (actions) actions.prepend(buildAdminDropdown());
    }
    translateAdminDOM(getLang());
    startObserver();
  }

  window.playarrI18n = {
    LANGS, DICT, SVG_FLAGS, getLang, setLang, detectIfUnset, t,
    svgFlag, translateFooter, translateAdminDOM, mountSwitcher
  };
})();

// SPDX-License-Identifier: GPL-2.0-only
'use strict';

(function () {
  const LANGS = [
    { code: 'en', cc: 'gb', label: 'English' },
    { code: 'ro', cc: 'ro', label: 'Română' },
    { code: 'es', cc: 'es', label: 'Español' },
    { code: 'fr', cc: 'fr', label: 'Français' },
    { code: 'de', cc: 'de', label: 'Deutsch' },
    { code: 'it', cc: 'it', label: 'Italiano' }
  ];

  const DICT = {
    en: {
      'nav.games': 'Games',
      'nav.tags': 'Tags & Filters',
      'nav.videos': 'Video Cache',
      'nav.feeds': 'Feeds',
      'nav.consoles': 'Installed Games',
      'nav.saves': 'Save Backups',
      'nav.activate': 'Activate Console',
      'nav.folders': 'Folders',
      'nav.scanning': 'Scanning',
      'nav.metadata': 'Metadata',
      'nav.general': 'General',
      'nav.status': 'Status',
      'nav.tasks': 'Tasks',
      'nav.audit': 'Audit',
      'nav.clients': 'Clients',
      'nav.analytics': 'Analytics',
      'nav.downloads': 'Downloads',
      'nav.logs': 'Logs',
      'nav.users': 'Users',
      'search.placeholder': 'Search games, Title IDs, Content IDs…',
      'footer.guide': 'Setup Guide',
      'footer.contact': 'Contact',
      'footer.online': 'online',
      'login.tab_login': 'Login',
      'login.tab_register': 'Register',
      'login.subtitle': 'Sign in to access your game library, consoles & save backups.',
      'login.user_label': 'Username or email',
      'login.admin_label': 'Administrator username',
      'login.password': 'Password',
      'login.submit': 'Sign In',
      'login.reg_name': 'Display name',
      'login.reg_email': 'Email address',
      'login.reg_pass': 'Password (min 12 chars)',
      'login.reg_invite': 'Invite code (optional)',
      'login.reg_submit': 'Create Account',
      'login.or_google': 'or continue with Google',
      'login.google_in': 'Login with Google',
      'login.google_reg': 'Register with Google',
      'login.google_hint': 'New Google accounts are created automatically on first sign-in.',
      'login.forgot_activate': 'Forgot to activate your account?',
      'login.contact_cta': 'Suggestions or bugs? Contact us',
      'login.captcha_placeholder': 'Answer',
      'contact.page_title': 'Contact Playarr',
      'contact.heading': 'Want to get involved?',
      'contact.subtitle': 'Do you have suggestions? Found a bug? Use GitHub or leave us a message — it goes straight to the administrator email.',
      'contact.gh_server': 'GitHub Server Issues →',
      'contact.gh_client': 'GitHub PS4 Client Issues →',
      'contact.topic': 'Topic',
      'contact.topic_suggestion': 'Suggestion / Feature Idea',
      'contact.topic_bug': 'Bug Report',
      'contact.topic_involved': 'Want to Get Involved',
      'contact.topic_other': 'Other Message',
      'contact.name': 'Your name (optional)',
      'contact.email': 'Your email (optional, for a reply)',
      'contact.message': 'Message',
      'contact.message_ph': 'Tell us your idea, bug steps, or how you would like to contribute...',
      'contact.send': 'Send Message',
      'contact.sent_ok': 'Thank you! Your message has been sent to the administrator.',
      'contact.back': '← Back to Playarr',
      'recovery.back': '← Back to Login'
    },
    ro: {
      'nav.games': 'Jocuri',
      'nav.tags': 'Etichete & Filtre',
      'nav.videos': 'Cache Video',
      'nav.feeds': 'Feed-uri',
      'nav.consoles': 'Jocuri Instalate',
      'nav.saves': 'Backup Salvări',
      'nav.activate': 'Activează Consola',
      'nav.folders': 'Foldere',
      'nav.scanning': 'Scanare',
      'nav.metadata': 'Metadate',
      'nav.general': 'General',
      'nav.status': 'Status',
      'nav.tasks': 'Sarcini',
      'nav.audit': 'Audit',
      'nav.clients': 'Clienți',
      'nav.analytics': 'Analitice',
      'nav.downloads': 'Descărcări',
      'nav.logs': 'Jurnale',
      'nav.users': 'Utilizatori',
      'search.placeholder': 'Caută jocuri, Title ID, Content ID…',
      'footer.guide': 'Ghid Instalare',
      'footer.contact': 'Contact',
      'footer.online': 'online',
      'login.tab_login': 'Autentificare',
      'login.tab_register': 'Înregistrare',
      'login.subtitle': 'Conectează-te pentru a accesa biblioteca, consolele și backup-ul salvărilor.',
      'login.user_label': 'Utilizator sau email',
      'login.admin_label': 'Utilizator administrator',
      'login.password': 'Parolă',
      'login.submit': 'Intră în cont',
      'login.reg_name': 'Nume afișat',
      'login.reg_email': 'Adresă de email',
      'login.reg_pass': 'Parolă (min 12 caractere)',
      'login.reg_invite': 'Cod de invitație (opțional)',
      'login.reg_submit': 'Creează cont',
      'login.or_google': 'sau continuă cu Google',
      'login.google_in': 'Intră cu Google',
      'login.google_reg': 'Cont nou cu Google',
      'login.google_hint': 'Conturile noi cu Google se creează automat la prima autentificare.',
      'login.forgot_activate': 'Ai uitat să activezi contul?',
      'login.contact_cta': 'Sugestii sau bug-uri? Contactează-ne',
      'login.captcha_placeholder': 'Răspuns',
      'contact.page_title': 'Contact Playarr',
      'contact.heading': 'Vrei să te implici?',
      'contact.subtitle': 'Ai sugestii sau ai găsit un bug? Folosește GitHub sau lasă-ne un mesaj — ajunge direct pe emailul administratorului.',
      'contact.gh_server': 'GitHub Server Issues →',
      'contact.gh_client': 'GitHub PS4 Client Issues →',
      'contact.topic': 'Subiect',
      'contact.topic_suggestion': 'Sugestie / Idee nouă',
      'contact.topic_bug': 'Raportare Bug',
      'contact.topic_involved': 'Vreau să mă implic',
      'contact.topic_other': 'Alt mesaj',
      'contact.name': 'Numele tău (opțional)',
      'contact.email': 'Emailul tău (opțional, pentru răspuns)',
      'contact.message': 'Mesaj',
      'contact.message_ph': 'Spune-ne ideea ta, pașii pentru a reproduce bug-ul sau cum vrei să contribui...',
      'contact.send': 'Trimite mesajul',
      'contact.sent_ok': 'Mulțumim! Mesajul tău a fost trimis către administrator.',
      'contact.back': '← Înapoi la Playarr',
      'recovery.back': '← Înapoi la Autentificare'
    },
    es: {
      'nav.games': 'Juegos',
      'nav.tags': 'Etiquetas y Filtros',
      'nav.videos': 'Caché de Video',
      'nav.feeds': 'Feeds',
      'nav.consoles': 'Juegos Instalados',
      'nav.saves': 'Copias de Guardado',
      'nav.activate': 'Activar Consola',
      'nav.folders': 'Carpetas',
      'nav.scanning': 'Escaneo',
      'nav.metadata': 'Metadatos',
      'nav.general': 'General',
      'nav.status': 'Estado',
      'nav.tasks': 'Tareas',
      'nav.audit': 'Auditoría',
      'nav.clients': 'Clientes',
      'nav.analytics': 'Analíticas',
      'nav.downloads': 'Descargas',
      'nav.logs': 'Registros',
      'nav.users': 'Usuarios',
      'search.placeholder': 'Buscar juegos, Title ID, Content ID…',
      'footer.guide': 'Guía de Instalación',
      'footer.contact': 'Contacto',
      'footer.online': 'en línea',
      'login.tab_login': 'Iniciar sesión',
      'login.tab_register': 'Registrarse',
      'login.subtitle': 'Inicia sesión para acceder a tu biblioteca, consolas y copias de guardado.',
      'login.user_label': 'Usuario o correo',
      'login.admin_label': 'Usuario administrador',
      'login.password': 'Contraseña',
      'login.submit': 'Entrar',
      'login.reg_name': 'Nombre visible',
      'login.reg_email': 'Correo electrónico',
      'login.reg_pass': 'Contraseña (mín. 12 caracteres)',
      'login.reg_invite': 'Código de invitación (opcional)',
      'login.reg_submit': 'Crear cuenta',
      'login.or_google': 'o continúa con Google',
      'login.google_in': 'Entrar con Google',
      'login.google_reg': 'Registrarse con Google',
      'login.google_hint': 'Las nuevas cuentas de Google se crean automáticamente al iniciar sesión.',
      'login.forgot_activate': '¿Olvidaste activar tu cuenta?',
      'login.contact_cta': '¿Sugerencias o errores? Contáctanos',
      'login.captcha_placeholder': 'Respuesta',
      'contact.page_title': 'Contactar Playarr',
      'contact.heading': '¿Quieres participar?',
      'contact.subtitle': '¿Tienes sugerencias? ¿Encontraste un error? Usa GitHub o déjanos un mensaje: llega directamente al correo del administrador.',
      'contact.gh_server': 'GitHub Server Issues →',
      'contact.gh_client': 'GitHub PS4 Client Issues →',
      'contact.topic': 'Tema',
      'contact.topic_suggestion': 'Sugerencia / Idea',
      'contact.topic_bug': 'Reporte de error',
      'contact.topic_involved': 'Quiero colaborar',
      'contact.topic_other': 'Otro mensaje',
      'contact.name': 'Tu nombre (opcional)',
      'contact.email': 'Tu correo (opcional, para respuesta)',
      'contact.message': 'Mensaje',
      'contact.message_ph': 'Cuéntanos tu idea, los pasos del error o cómo te gustaría contribuir...',
      'contact.send': 'Enviar mensaje',
      'contact.sent_ok': '¡Gracias! Tu mensaje ha sido enviado al administrador.',
      'contact.back': '← Volver a Playarr',
      'recovery.back': '← Volver al inicio de sesión'
    },
    fr: {
      'nav.games': 'Jeux',
      'nav.tags': 'Tags & Filtres',
      'nav.videos': 'Cache Vidéo',
      'nav.feeds': 'Flux',
      'nav.consoles': 'Jeux Installés',
      'nav.saves': 'Sauvegardes',
      'nav.activate': 'Activer la Console',
      'nav.folders': 'Dossiers',
      'nav.scanning': 'Analyse',
      'nav.metadata': 'Métadonnées',
      'nav.general': 'Général',
      'nav.status': 'Statut',
      'nav.tasks': 'Tâches',
      'nav.audit': 'Audit',
      'nav.clients': 'Clients',
      'nav.analytics': 'Statistiques',
      'nav.downloads': 'Téléchargements',
      'nav.logs': 'Journaux',
      'nav.users': 'Utilisateurs',
      'search.placeholder': 'Rechercher des jeux, Title ID, Content ID…',
      'footer.guide': 'Guide d’installation',
      'footer.contact': 'Contact',
      'footer.online': 'en ligne',
      'login.tab_login': 'Connexion',
      'login.tab_register': 'Inscription',
      'login.subtitle': 'Connectez-vous pour accéder à votre bibliothèque, vos consoles et vos sauvegardes.',
      'login.user_label': 'Utilisateur ou email',
      'login.admin_label': 'Utilisateur administrateur',
      'login.password': 'Mot de passe',
      'login.submit': 'Se connecter',
      'login.reg_name': 'Nom affiché',
      'login.reg_email': 'Adresse email',
      'login.reg_pass': 'Mot de passe (min 12 car.)',
      'login.reg_invite': 'Code d’invitation (optionnel)',
      'login.reg_submit': 'Créer un compte',
      'login.or_google': 'ou continuer avec Google',
      'login.google_in': 'Connexion avec Google',
      'login.google_reg': 'S’inscrire avec Google',
      'login.google_hint': 'Les nouveaux comptes Google sont créés automatiquement.',
      'login.forgot_activate': 'Vous avez oublié d’activer votre compte ?',
      'login.contact_cta': 'Suggestions ou bugs ? Contactez-nous',
      'login.captcha_placeholder': 'Réponse',
      'contact.page_title': 'Contacter Playarr',
      'contact.heading': 'Envie de participer ?',
      'contact.subtitle': 'Vous avez des suggestions ou un bug à signaler ? Utilisez GitHub ou laissez-nous un message — envoyé directement à l’administrateur.',
      'contact.gh_server': 'GitHub Server Issues →',
      'contact.gh_client': 'GitHub PS4 Client Issues →',
      'contact.topic': 'Sujet',
      'contact.topic_suggestion': 'Suggestion / Idée',
      'contact.topic_bug': 'Signaler un bug',
      'contact.topic_involved': 'Je veux contribuer',
      'contact.topic_other': 'Autre message',
      'contact.name': 'Votre nom (optionnel)',
      'contact.email': 'Votre email (optionnel, pour répondre)',
      'contact.message': 'Message',
      'contact.message_ph': 'Décrivez votre idée, le bug rencontré ou comment vous souhaitez aider...',
      'contact.send': 'Envoyer le message',
      'contact.sent_ok': 'Merci ! Votre message a bien été envoyé à l’administrateur.',
      'contact.back': '← Retour à Playarr',
      'recovery.back': '← Retour à la connexion'
    },
    de: {
      'nav.games': 'Spiele',
      'nav.tags': 'Tags & Filter',
      'nav.videos': 'Video-Cache',
      'nav.feeds': 'Feeds',
      'nav.consoles': 'Installierte Spiele',
      'nav.saves': 'Speicherstände',
      'nav.activate': 'Konsole aktivieren',
      'nav.folders': 'Ordner',
      'nav.scanning': 'Scannen',
      'nav.metadata': 'Metadaten',
      'nav.general': 'Allgemein',
      'nav.status': 'Status',
      'nav.tasks': 'Aufgaben',
      'nav.audit': 'Prüfung',
      'nav.clients': 'Clients',
      'nav.analytics': 'Statistiken',
      'nav.downloads': 'Downloads',
      'nav.logs': 'Protokolle',
      'nav.users': 'Benutzer',
      'search.placeholder': 'Spiele, Title IDs, Content IDs suchen…',
      'footer.guide': 'Installationsanleitung',
      'footer.contact': 'Kontakt',
      'footer.online': 'online',
      'login.tab_login': 'Anmelden',
      'login.tab_register': 'Registrieren',
      'login.subtitle': 'Melde dich an, um auf Bibliothek, Konsolen und Backups zuzugreifen.',
      'login.user_label': 'Benutzername oder E-Mail',
      'login.admin_label': 'Administrator-Benutzername',
      'login.password': 'Passwort',
      'login.submit': 'Anmelden',
      'login.reg_name': 'Anzeigename',
      'login.reg_email': 'E-Mail-Adresse',
      'login.reg_pass': 'Passwort (mind. 12 Zeichen)',
      'login.reg_invite': 'Einladungscode (optional)',
      'login.reg_submit': 'Konto erstellen',
      'login.or_google': 'oder weiter mit Google',
      'login.google_in': 'Mit Google anmelden',
      'login.google_reg': 'Mit Google registrieren',
      'login.google_hint': 'Neue Google-Konten werden beim ersten Login automatisch erstellt.',
      'login.forgot_activate': 'Konto noch nicht aktiviert?',
      'login.contact_cta': 'Vorschläge oder Fehler? Kontaktiere uns',
      'login.captcha_placeholder': 'Antwort',
      'contact.page_title': 'Playarr Kontakt',
      'contact.heading': 'Möchtest du mitmachen?',
      'contact.subtitle': 'Hast du Vorschläge oder einen Bug gefunden? Nutze GitHub oder schreibe uns direkt eine Nachricht an den Administrator.',
      'contact.gh_server': 'GitHub Server Issues →',
      'contact.gh_client': 'GitHub PS4 Client Issues →',
      'contact.topic': 'Thema',
      'contact.topic_suggestion': 'Vorschlag / Idee',
      'contact.topic_bug': 'Fehler melden',
      'contact.topic_involved': 'Ich möchte helfen',
      'contact.topic_other': 'Sonstige Nachricht',
      'contact.name': 'Dein Name (optional)',
      'contact.email': 'Deine E-Mail (optional, für Antwort)',
      'contact.message': 'Nachricht',
      'contact.message_ph': 'Beschreibe deine Idee, den Fehler oder wie du mitwirken möchtest...',
      'contact.send': 'Nachricht senden',
      'contact.sent_ok': 'Danke! Deine Nachricht wurde an den Administrator gesendet.',
      'contact.back': '← Zurück zu Playarr',
      'recovery.back': '← Zurück zum Login'
    },
    it: {
      'nav.games': 'Giochi',
      'nav.tags': 'Tag & Filtri',
      'nav.videos': 'Cache Video',
      'nav.feeds': 'Feed',
      'nav.consoles': 'Giochi Installati',
      'nav.saves': 'Backup Salvataggi',
      'nav.activate': 'Attiva Console',
      'nav.folders': 'Cartelle',
      'nav.scanning': 'Scansione',
      'nav.metadata': 'Metadati',
      'nav.general': 'Generale',
      'nav.status': 'Stato',
      'nav.tasks': 'Attività',
      'nav.audit': 'Audit',
      'nav.clients': 'Client',
      'nav.analytics': 'Statistiche',
      'nav.downloads': 'Download',
      'nav.logs': 'Log',
      'nav.users': 'Utenti',
      'search.placeholder': 'Cerca giochi, Title ID, Content ID…',
      'footer.guide': 'Guida Installazione',
      'footer.contact': 'Contatti',
      'footer.online': 'online',
      'login.tab_login': 'Accedi',
      'login.tab_register': 'Registrati',
      'login.subtitle': 'Accedi per gestire la tua libreria, console e backup dei salvataggi.',
      'login.user_label': 'Utente o email',
      'login.admin_label': 'Utente amministratore',
      'login.password': 'Password',
      'login.submit': 'Entra',
      'login.reg_name': 'Nome visualizzato',
      'login.reg_email': 'Indirizzo email',
      'login.reg_pass': 'Password (min 12 caratteri)',
      'login.reg_invite': 'Codice invito (opzionale)',
      'login.reg_submit': 'Crea account',
      'login.or_google': 'oppure continua con Google',
      'login.google_in': 'Accedi con Google',
      'login.google_reg': 'Registrati con Google',
      'login.google_hint': 'I nuovi account Google vengono creati automaticamente al primo accesso.',
      'login.forgot_activate': 'Hai dimenticato di attivare l’account?',
      'login.contact_cta': 'Suggerimenti o bug? Contattaci',
      'login.captcha_placeholder': 'Risposta',
      'contact.page_title': 'Contatta Playarr',
      'contact.heading': 'Vuoi partecipare?',
      'contact.subtitle': 'Hai suggerimenti o hai trovato un bug? Usa GitHub oppure lasciaci un messaggio — arriva direttamente all’amministratore.',
      'contact.gh_server': 'GitHub Server Issues →',
      'contact.gh_client': 'GitHub PS4 Client Issues →',
      'contact.topic': 'Argomento',
      'contact.topic_suggestion': 'Suggerimento / Idea',
      'contact.topic_bug': 'Segnalazione bug',
      'contact.topic_involved': 'Voglio contribuire',
      'contact.topic_other': 'Altro messaggio',
      'contact.name': 'Il tuo nome (opzionale)',
      'contact.email': 'La tua email (opzionale, per risposta)',
      'contact.message': 'Messaggio',
      'contact.message_ph': 'Raccontaci la tua idea, i passaggi del bug o come vuoi aiutare...',
      'contact.send': 'Invia messaggio',
      'contact.sent_ok': 'Grazie! Il tuo messaggio è stato inviato all’amministratore.',
      'contact.back': '← Torna a Playarr',
      'recovery.back': '← Torna al login'
    }
  };

  function isValid(code) {
    return Boolean(code && DICT[code]);
  }

  function setLang(code) {
    if (!isValid(code)) return;
    localStorage.setItem('ps4_ui_lang', code);
    localStorage.setItem('playarr_guide_lang', code);
    document.documentElement.lang = code;
  }

  function getLang() {
    const q = new URLSearchParams(location.search).get('lang');
    if (isValid(q)) { setLang(q); return q; }
    const s1 = localStorage.getItem('ps4_ui_lang');
    if (isValid(s1)) return s1;
    const s2 = localStorage.getItem('playarr_guide_lang');
    if (isValid(s2)) { setLang(s2); return s2; }
    return 'en';
  }

  async function detectIfUnset() {
    const q = new URLSearchParams(location.search).get('lang');
    if (isValid(q)) { setLang(q); return q; }
    if (isValid(localStorage.getItem('ps4_ui_lang')) || isValid(localStorage.getItem('playarr_guide_lang'))) {
      return getLang();
    }
    try {
      const r = await fetch('/api/v1/guide/lang', { cache: 'no-store' });
      if (r.ok) {
        const d = await r.json();
        if (isValid(d.lang)) { setLang(d.lang); return d.lang; }
      }
    } catch {}
    return 'en';
  }

  function t(key, fallback) {
    const code = getLang();
    return (DICT[code] && DICT[code][key]) || DICT.en[key] || fallback || key;
  }

  function buildSwitcher(cls) {
    const cur = getLang();
    const wrap = document.createElement('div');
    wrap.className = cls || 'lang-switcher';
    wrap.setAttribute('aria-label', 'Language selector');
    for (const item of LANGS) {
      const btn = document.createElement('button');
      btn.type = 'button';
      btn.className = 'lang-flag-btn' + (item.code === cur ? ' active' : '');
      btn.title = item.label;
      btn.setAttribute('aria-label', item.label);
      const img = document.createElement('img');
      img.src = `https://flagcdn.com/w20/${item.cc}.png`;
      img.srcset = `https://flagcdn.com/w40/${item.cc}.png 2x`;
      img.width = 18;
      img.height = 13;
      img.alt = item.code.toUpperCase();
      img.className = 'flag-img';
      img.onerror = () => { btn.textContent = item.code.toUpperCase(); };
      btn.append(img);
      btn.onclick = () => {
        if (item.code === getLang()) return;
        setLang(item.code);
        const url = new URL(location.href);
        if (url.searchParams.has('lang')) {
          url.searchParams.set('lang', item.code);
          location.href = url.toString();
        } else {
          location.reload();
        }
      };
      wrap.append(btn);
    }
    return wrap;
  }

  function translateFooter() {
    const guideLink = document.querySelector('footer a[href="/guide"]');
    if (guideLink) guideLink.textContent = t('footer.guide', 'Setup Guide');
    const contactLink = document.querySelector('footer a[href="/contact"]');
    if (contactLink) contactLink.textContent = t('footer.contact', 'Contact');
  }

  function mountSwitcher() {
    if (document.querySelector('.lang-switcher-mounted')) return;
    if (location.pathname === '/guide') return; // guide.js has its own inline flag bar synced via playarr_guide_lang.
    const isAuth = document.body.classList.contains('auth-screen') ||
      ['/login', '/contact', '/recovery', '/confirm-code', '/verify', '/setup'].includes(location.pathname);
    if (isAuth) {
      const sw = buildSwitcher('lang-switcher lang-switcher-floating lang-switcher-mounted');
      document.body.append(sw);
    } else {
      const actions = document.querySelector('.top-actions');
      if (actions) {
        const sw = buildSwitcher('lang-switcher lang-switcher-header lang-switcher-mounted');
        actions.prepend(sw);
      }
    }
  }

  window.playarrI18n = {
    LANGS,
    DICT,
    getLang,
    setLang,
    detectIfUnset,
    t,
    buildSwitcher,
    translateFooter,
    mountSwitcher
  };
})();

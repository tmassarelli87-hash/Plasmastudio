function studio() {
  return {
    themeConfig: {name:'solstice',displayName:'Solstice',background:'#151a1e',foreground:'#f4f3ec',accent:'#d8f36a',surface:'#252d30',muted:'#a4b0ab',opacity:90,radius:12,panelPosition:'bottom',wallpaperUrl:'',iconSet:'',menuIcon:''},
    step: 1, highestStep: 1, prompt: '', image: null, imagePreview: '', wallpapers: [], wallpaperQuery: '',
    wallpaperSource: 'gradient', wallpaperReferenceURL: '', choosingReference: false, serverAIAvailable: false, aiProvider: 'google', aiKey: '', busyAI: false, busySearch: false, busyDownload: false,
    palettes: [], originalPalette: null, selectedPalette: -1, busyPalettes: false,
    iconSets: [], busyIcons: false, busyIconPreview: false, busyIconDownload: false, iconSuggestionSignature: '', iconQuery: '', iconEffectiveQuery: '', iconError: '', previewIconSet: '', previewIcons: {}, iconPreviews: {}, iconPreviewErrors: {}, iconPreviewVersion: 0, iconObserver: null,
    dragging: false, panelLayout: 'classic', windowMood: 'flat', lightMode: false, detailsOpen: true, editorCollapsed: false, navExpanded: {inspiration:true, details:true, export:true},
    modalOpen: false, message: '', toastTimer: null, time: '', date: '',
    windows: {dolphin: true, konsole: true}, maximized: '',
    colors: [{key:'background',label:'BgPrimary',description:'Sfondo'}, {key:'surface',label:'BgSecondary',description:'Superfici'}, {key:'foreground',label:'FgPrimary',description:'Testo'}, {key:'accent',label:'Accent',description:'Accento'}, {key:'muted',label:'Muted',description:'Testo secondario'}],
    menuIcons: [{value:'',label:'Predefinita',icon:'orbit'},{value:'view-applications',label:'Griglia',icon:'layout-grid'},{value:'system-search',label:'Cerca',icon:'search'},{value:'user-home',label:'Casa',icon:'house'},{value:'preferences-system',label:'Ingranaggio',icon:'settings'}],
    async init() {
      this.updateClock();
      setInterval(() => this.updateClock(), 1000);
      try {
        const status = await this.request('/api/status');
        this.serverAIAvailable = status.aiAvailable;
        this.themeConfig = status.defaultTheme;
        this.themeConfig.iconFallback = this.themeConfig.iconFallback || '';
        this.panelLayout = this.themeConfig.panelPosition === 'top' ? 'top' : 'classic';
      } catch (error) { this.notify(error.message); }
      try { this.iconSets = await this.request('/api/icon-sets'); } catch (error) { this.notify(error.message); }
      this.$nextTick(() => lucide.createIcons());
    },
    updateClock() {
      const now = new Date();
      this.time = now.toLocaleTimeString('it-IT', {hour:'2-digit', minute:'2-digit'});
      this.date = now.toLocaleDateString('it-IT', {day:'2-digit', month:'short'});
    },
    notify(message) {
      this.message = message;
      clearTimeout(this.toastTimer);
      this.toastTimer = setTimeout(() => { this.message = ''; }, 6000);
    },
    get aiAvailable() { return this.serverAIAvailable || !!this.aiKey.trim(); },
    async request(url, options = {}) {
      const headers = new Headers(options.headers || {});
      if (this.aiKey.trim() && ['/api/suggest', '/api/palettes', '/api/references', '/api/icon-sets/search'].includes(url)) {
        headers.set('X-AI-Provider', this.aiProvider);
        headers.set('X-AI-Key', this.aiKey.trim());
      }
      const response = await fetch(url, {...options, headers});
      if (!response.ok) {
        let detail;
        try { detail = await response.json(); } catch (_) {}
        throw new Error(detail?.error || 'Qualcosa è andato storto. Riprova.');
      }
      return response.json();
    },
    async addImage(files) {
      const file = files && files[0];
      if (!file) return;
      if (!['image/jpeg','image/png','image/webp'].includes(file.type) || file.size > 2 * 1024 * 1024) {
        this.notify('Scegli un file JPEG, PNG o WebP fino a 2 MiB.'); return;
      }
      try {
        const dataUrl = await new Promise((resolve, reject) => {
          const reader = new FileReader();
          reader.onload = () => resolve(reader.result);
          reader.onerror = reject;
          reader.readAsDataURL(file);
        });
        this.image = {name: file.name, dataUrl};
        this.imagePreview = dataUrl;
        this.wallpaperSource = 'image';
        this.themeConfig.wallpaperUrl = '';
        this.wallpaperReferenceURL = '';
        this.choosingReference = false;
      } catch (_) { this.notify('Impossibile leggere l’immagine.'); }
    },
    removeImage() {
      this.image = null;
      this.imagePreview = '';
      if (this.wallpaperSource === 'image') this.wallpaperSource = 'gradient';
      if (this.$refs.imageInput) this.$refs.imageInput.value = '';
    },
    selectWallpaper(wallpaper) {
      this.themeConfig.wallpaperUrl = wallpaper.path;
      this.wallpaperReferenceURL = wallpaper.thumbs.small;
      this.wallpaperSource = 'wallhaven';
    },
    clearWallpaper() {
      this.wallpaperSource = 'gradient';
      this.themeConfig.wallpaperUrl = '';
      this.wallpaperReferenceURL = '';
    },
    inspiration() {
      return {prompt: this.prompt.trim() || 'Crea un tema KDE ispirato all’immagine di riferimento.', images: this.image ? [{dataUrl:this.image.dataUrl}] : [], referenceUrl: this.wallpaperReferenceURL};
    },
    async search() {
      if (!this.wallpaperQuery.trim()) { this.notify('Inserisci un termine di ricerca.'); return; }
      this.busySearch = true;
      try {
        this.wallpapers = await this.request('/api/wallpapers?q=' + encodeURIComponent(this.wallpaperQuery.trim())) || [];
        if (!this.wallpapers.length) this.notify('Nessuno sfondo trovato. Prova un’altra ricerca.');
      } catch (error) { this.notify(error.message); } finally { this.busySearch = false; }
    },
    async suggest(skipReference = false) {
      if (!this.prompt.trim() && !this.image) { this.notify('Descrivi il tema o aggiungi un’immagine di riferimento.'); return; }
      if (!this.aiAvailable) { this.notify('Inserisci una chiave API o configura l’assistente sul server.'); return; }
      this.busyAI = true;
      try {
        if (!skipReference && !this.image && !this.wallpaperReferenceURL) {
          this.choosingReference = true;
          this.busySearch = true;
          try {
            const result = await this.request('/api/references', {method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify({prompt:this.prompt.trim()})});
            this.wallpaperQuery = result.query;
            this.wallpapers = result.wallpapers || [];
            if (!this.wallpapers.length) this.notify('Nessun riferimento trovato. Modifica la ricerca o continua senza immagine.');
          } finally { this.busySearch = false; }
          return;
        }
        const selectedWallpaper = this.themeConfig.wallpaperUrl;
        const proposal = await this.request('/api/suggest', {method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify(this.inspiration())});
        proposal.wallpaperUrl = selectedWallpaper;
        proposal.iconFallback = this.themeConfig.iconFallback || '';
        this.themeConfig = proposal;
        this.palettes = [];
        this.originalPalette = null;
        this.selectedPalette = -1;
        this.iconSuggestionSignature = '';
        this.choosingReference = false;
        this.panelLayout = proposal.panelPosition === 'top' ? 'top' : 'classic';
        this.lightMode = false;
        this.step = 2;
        this.highestStep = Math.max(this.highestStep, 2);
        this.$nextTick(() => lucide.createIcons());
      } catch (error) { this.notify(error.message); } finally { this.busyAI = false; }
    },
    paletteFromTheme() {
      const {background, surface, foreground, accent, muted} = this.themeConfig;
      return {name:'Originale', background, surface, foreground, accent, muted};
    },
    selectPalette(palette, index) {
      for (const key of ['background', 'surface', 'foreground', 'accent', 'muted']) this.themeConfig[key] = palette[key];
      this.selectedPalette = index;
    },
    async generatePalettes() {
      if (!this.aiAvailable) { this.notify('Configura l’AI per generare nuove palette.'); return; }
      this.busyPalettes = true;
      try {
        const current = this.paletteFromTheme();
        const result = await this.request('/api/palettes', {method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify({...this.inspiration(), theme:this.themeConfig})});
        this.originalPalette = current;
        this.palettes = result;
        this.selectedPalette = -1;
      } catch (error) { this.notify(error.message); } finally { this.busyPalettes = false; }
    },
    openFinish() {
      this.step = 3;
      this.highestStep = 3;
      if (!this.palettes.length && this.aiAvailable && !this.busyPalettes) this.generatePalettes();
      if (!this.iconSuggestionSignature && !this.busyIcons) this.recommendIcons();
      this.$nextTick(() => lucide.createIcons());
    },
    goToSection(targetStep, selector) {
      this.editorCollapsed = false;
      if (targetStep === 3 && this.step !== 3) this.openFinish();
      else { this.step = targetStep; this.highestStep = Math.max(this.highestStep, targetStep); }
      if (selector === '.fine-accordion') this.detailsOpen = true;
      this.$nextTick(() => requestAnimationFrame(() => {
        const target = document.querySelector(selector);
        if (target) target.scrollIntoView({behavior:'smooth', block:'start'});
      }));
    },
    iconSignature() {
      const {background, surface, foreground, accent, muted, opacity, radius, panelPosition} = this.themeConfig;
      return JSON.stringify([this.prompt.trim(), background, surface, foreground, accent, muted, opacity, radius, panelPosition, this.panelLayout, this.windowMood]);
    },
    async recommendIcons(useCustomQuery = false) {
      if (useCustomQuery && !this.iconQuery.trim()) { this.notify('Inserisci almeno una parola per la ricerca.'); return; }
      const signature = this.iconSignature();
      this.busyIcons = true;
      this.iconError = '';
      const controller = new AbortController();
      const timer = setTimeout(() => controller.abort(), 28000);
      try {
        const prompt = this.inspiration().prompt + `\nStile pannello: ${this.panelLayout}; finestre: ${this.windowMood}.`;
        const payload = {prompt, theme:this.themeConfig};
        if (useCustomQuery) payload.query = this.iconQuery.trim();
        const result = await this.request('/api/icon-sets/search', {method:'POST', signal:controller.signal, headers:{'Content-Type':'application/json'}, body:JSON.stringify(payload)});
        this.iconSets = result.sets || [];
        this.iconQuery = result.query;
        this.iconEffectiveQuery = result.effectiveQuery || '';
        this.iconSuggestionSignature = signature;
        this.loadIconPreviews(this.iconSets);
        if (!this.iconSets.length) this.iconError = 'Nessun set compatibile trovato. Riprova con un altro prompt.';
      } catch (error) {
        this.iconError = error.name === 'AbortError' ? 'La ricerca ha impiegato troppo tempo. Riprova.' : error.message;
        this.notify(this.iconError);
      } finally { clearTimeout(timer); this.busyIcons = false; }
    },
    loadIconPreviews(sets) {
      const version = ++this.iconPreviewVersion;
      if (this.iconObserver) this.iconObserver.disconnect();
      this.iconPreviews = {};
      this.iconPreviewErrors = {};
      for (const set of sets) if (set.previewIcons) this.iconPreviews[set.id] = set.previewIcons;
      const queue = [];
      let running = false;
      const worker = async () => {
        if (running) return;
        running = true;
        while (queue.length && version === this.iconPreviewVersion) {
          const set = queue.shift();
          try {
            const result = await this.request('/api/icon-sets/' + encodeURIComponent(set.id) + '/preview', {signal:AbortSignal.timeout(18000)});
            if (version === this.iconPreviewVersion) this.iconPreviews[set.id] = result.icons;
          } catch (_) { if (version === this.iconPreviewVersion) this.iconPreviewErrors[set.id] = true; }
        }
        running = false;
      };
      this.$nextTick(() => {
        if (version !== this.iconPreviewVersion) return;
        const observer = new IntersectionObserver(entries => {
          for (const entry of entries) {
            if (!entry.isIntersecting) continue;
            observer.unobserve(entry.target);
            const set = sets.find(item => item.id === entry.target.dataset.iconSet);
            if (set && !this.iconPreviews[set.id]) queue.push(set);
          }
          worker();
        }, {root:document.querySelector('.icon-options'), rootMargin:'80px'});
        this.iconObserver = observer;
        document.querySelectorAll('.icon-option-wrap[data-icon-set]').forEach(element => observer.observe(element));
      });
    },
    iconURL(set, name) {
      if (!/^[a-z0-9]+(?:-[a-z0-9]+)*$/.test(set || '') || !/^[a-z0-9]+(?:-[a-z0-9]+)*$/.test(name || '')) return '';
      return `/api/icon-sets/${set}/icons/${name}`;
    },
    iconStyle(set, name) {
      const path = this.iconURL(set, name);
      if (!path) return {};
      const url = `url('${path}')`;
      return {maskImage:url, webkitMaskImage:url, backgroundColor:this.themeConfig.accent};
    },
    async previewSet(set) {
      this.busyIconPreview = true;
      try {
        const result = this.iconPreviews[set.id] ? {icons:this.iconPreviews[set.id]} : await this.request('/api/icon-sets/' + encodeURIComponent(set.id) + '/preview', {signal:AbortSignal.timeout(18000)});
        this.iconPreviews[set.id] = result.icons;
        delete this.iconPreviewErrors[set.id];
        this.previewIconSet = set.id;
        this.previewIcons = result.icons;
      } catch (error) { this.notify(error.name === 'TimeoutError' ? 'Anteprima non disponibile: riprova.' : error.message); }
      finally { this.busyIconPreview = false; }
    },
    async prepareIcons() {
      if (!this.previewIconSet) return;
      const id = this.previewIconSet;
      this.busyIconDownload = true;
      try {
        const result = await this.request('/api/icon-sets/' + encodeURIComponent(id) + '/prepare', {method:'POST', signal:AbortSignal.timeout(30000)});
        this.themeConfig.iconSet = id;
        if (this.previewIconSet === id) this.previewIcons = result.icons;
        this.notify(`${result.count} icone pronte per il pacchetto.`);
      } catch (error) { this.notify(error.name === 'TimeoutError' ? 'Download icone scaduto. Riprova.' : error.message); }
      finally { this.busyIconDownload = false; }
    },
    useSystemIcons() { this.previewIconSet = ''; this.previewIcons = {}; this.themeConfig.iconSet = ''; },
    setPanel(layout) {
      this.panelLayout = layout;
      this.themeConfig.panelPosition = layout === 'top' ? 'top' : 'bottom';
    },
    setMood(mood) {
      this.windowMood = mood;
      this.themeConfig.opacity = mood === 'glass' ? 70 : 100;
    },
    toggleMode() {
      for (const key of ['background', 'surface', 'foreground', 'muted']) {
        const value = this.themeConfig[key];
        if (/^#[0-9a-f]{6}$/i.test(value)) this.themeConfig[key] = '#' + (0xffffff ^ parseInt(value.slice(1), 16)).toString(16).padStart(6, '0');
      }
      this.lightMode = !this.lightMode;
    },
    previewStyle() {
      const theme = this.themeConfig;
      const image = this.wallpaperSource === 'wallhaven' ? theme.wallpaperUrl : '/assets/landscape.jpg';
      const icon = key => this.iconURL(this.previewIconSet, this.previewIcons[key]) || `/icon-sets/mdi/${key}.svg`;
      return {
        '--bg': theme.background, '--surface': theme.surface, '--fg': theme.foreground, '--accent': theme.accent,
        '--muted': theme.muted, '--radius': theme.radius + 'px', '--opacity': theme.opacity / 100,
        '--icon-folder': `url('${icon('folder')}')`, '--icon-home': `url('${icon('home')}')`,
        '--icon-terminal': `url('${icon('terminal')}')`, '--icon-browser': `url('${icon('browser')}')`,
        '--wallpaper': `url(${JSON.stringify(image)})`
      };
    },
    installCommand() {
      const name = /^[a-zA-Z0-9_-]{1,48}$/.test(this.themeConfig.name) ? this.themeConfig.name : 'tema';
      return `tar -xzf ${name}.tar.gz && cd ${name} && ./install.sh`;
    },
    async download() {
      if (!/^[a-zA-Z0-9_-]{1,48}$/.test(this.themeConfig.name)) { this.notify('Il nome può contenere solo lettere, numeri, trattini e underscore.'); return; }
      if (this.previewIconSet && this.previewIconSet !== this.themeConfig.iconSet) { this.notify('Scarica prima le icone in anteprima o scegli quelle di sistema.'); return; }
      this.busyDownload = true;
      try {
        this.themeConfig.displayName = this.themeConfig.name;
        const response = await fetch('/api/generate', {method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify(this.themeConfig)});
        if (!response.ok) { const result = await response.json(); throw new Error(result.error || 'Impossibile creare il pacchetto.'); }
        const url = URL.createObjectURL(await response.blob());
        const link = document.createElement('a'); link.href = url; link.download = this.themeConfig.name + '.tar.gz'; link.click();
        setTimeout(() => URL.revokeObjectURL(url), 1000);
        this.notify('Pacchetto scaricato. Estrailo ed esegui install.sh.');
      } catch (error) { this.notify(error.message); } finally { this.busyDownload = false; }
    }
  };
}
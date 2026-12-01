function studio() {
  return {
    themeConfig: {name:'solstice',displayName:'Solstice',background:'#151a1e',foreground:'#f4f3ec',accent:'#d8f36a',surface:'#252d30',muted:'#a4b0ab',opacity:90,radius:12,panelPosition:'bottom',wallpaperUrl:'',iconSet:'',menuIcon:''},
    step: 1, highestStep: 1, prompt: '', image: null, imagePreview: '', wallpapers: [], wallpaperQuery: '', wallpaperActiveQuery: '', wallpaperPage: 0, wallpaperLastPage: 0,
    wallpaperSource: 'gradient', wallpaperReferenceURL: '', choosingReference: false, serverAIAvailable: false, aiProvider: 'google', aiKey: '', busyAI: false, busySearch: false, busyDownload: false,
    palettes: [], originalPalette: null, selectedPalette: -1, busyPalettes: false,
    iconSets: [], busyIconPreview: false, busyIconDownload: false, iconQuery: '', iconError: '', previewIconSet: '', previewIcons: {}, iconPreviews: {}, iconPreviewErrors: {}, iconPreviewRequests: {},
    localIconURLs: {}, localIconFiles: [], iconDownloadURL: '',
    kdeIcons: [], kdeQuery: '', kdeActiveQuery: '', kdePage: 0, kdeHasMore: false, kdeError: '', kdeLoading: false, kdeSuggesting: false, kdeSelected: null,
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
      try { this.iconSets = await this.request('/api/icon-sets'); } catch (error) { this.iconError = error.message; }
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
      if (this.aiKey.trim() && ['/api/suggest', '/api/palettes', '/api/references', '/api/kde-icons/suggest'].includes(url)) {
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
    async search(loadMore = false) {
      if (this.busySearch) return;
      const query = loadMore ? this.wallpaperActiveQuery : this.wallpaperQuery.trim();
      if (!query) { this.notify('Inserisci un termine di ricerca.'); return; }
      if (loadMore && this.wallpaperPage >= this.wallpaperLastPage) return;
      const page = loadMore ? this.wallpaperPage + 1 : 1;
      this.busySearch = true;
      try {
        const result = await this.request('/api/wallpapers?q=' + encodeURIComponent(query) + '&page=' + page);
        const existing = new Set(loadMore ? this.wallpapers.map(wallpaper => wallpaper.id) : []);
        const found = (result.wallpapers || []).filter(wallpaper => {
          if (existing.has(wallpaper.id)) return false;
          existing.add(wallpaper.id);
          return true;
        });
        this.wallpapers = loadMore ? [...this.wallpapers, ...found] : found;
        this.wallpaperActiveQuery = query;
        this.wallpaperPage = result.currentPage;
        this.wallpaperLastPage = result.lastPage;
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
            this.wallpaperActiveQuery = result.query;
            this.wallpaperPage = result.currentPage;
            this.wallpaperLastPage = result.lastPage;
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
      this.loadIconPreviews();
      if (!this.kdePage && !this.kdeLoading && !this.kdeError) this.searchKDEIcons();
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
    get filteredIconSets() {
      const words = this.iconQuery.toLowerCase().trim().split(/\s+/).filter(Boolean);
      return this.iconSets.filter(set => {
        const text = [set.id, set.name, set.description, set.provider, set.keywords, set.license].join(' ').toLowerCase();
        return words.every(word => text.includes(word));
      });
    },
    async searchKDEIcons(more = false) {
      if (this.kdeLoading || this.kdeSuggesting) return;
      if (more && !this.kdeHasMore) return;
      const query = more ? this.kdeActiveQuery : this.kdeQuery.trim();
      const page = more ? this.kdePage + 1 : 1;
      this.kdeLoading = true;
      this.kdeError = '';
      try {
        const result = await this.request('/api/kde-icons?q=' + encodeURIComponent(query) + '&page=' + page, {signal:AbortSignal.timeout(25000)});
        const ids = new Set(more ? this.kdeIcons.map(item => item.id) : []);
        const items = result.items.filter(item => {
          if (ids.has(item.id)) return false;
          ids.add(item.id);
          return true;
        });
        this.kdeIcons = more ? [...this.kdeIcons, ...items] : items;
        this.kdePage = result.page;
        this.kdeHasMore = result.hasMore;
        this.kdeActiveQuery = query;
        this.$nextTick(() => lucide.createIcons());
      } catch (error) {
        this.kdeError = error.name === 'TimeoutError' ? 'KDE Store non risponde. Riprova.' : error.message;
      } finally { this.kdeLoading = false; }
    },
    async suggestKDEIcons() {
      if (!this.aiAvailable) { this.notify('Configura l’AI per suggerire una ricerca.'); return; }
      if (!this.prompt.trim()) { this.notify('Descrivi prima il tema nella sezione ispirazione.'); return; }
      this.kdeSuggesting = true;
      this.kdeError = '';
      try {
        const result = await this.request('/api/kde-icons/suggest', {method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify({prompt:this.prompt.trim(), theme:this.themeConfig})});
        this.kdeQuery = result.query;
      } catch (error) { this.kdeError = error.message; }
      finally { this.kdeSuggesting = false; }
      if (!this.kdeError) await this.searchKDEIcons();
    },
    async previewLocalIcons(files) {
      if (!files?.length) return;
      this.busyIconPreview = true;
      try {
        const all = Array.from(files);
        const indexes = all.filter(file => file.webkitRelativePath.split('/').pop() === 'index.theme');
        if (indexes.length !== 1) throw new Error('Scegli una cartella contenente un solo file index.theme.');
        const index = indexes[0];
        if (index.size > 256 * 1024) throw new Error('Il file index.theme è troppo grande.');
        const text = await index.text();
        const lines = text.split(/\r?\n/);
        const start = lines.findIndex(line => /^\s*\[Icon Theme\]\s*$/.test(line));
        if (start < 0) throw new Error('Il file index.theme non contiene la sezione Icon Theme.');
        const directories = [];
        for (const line of lines.slice(start + 1)) {
          if (/^\s*\[/.test(line)) break;
          const match = line.match(/^\s*(?:Directories|ScaledDirectories)\s*=\s*(.*)$/);
          if (match) directories.push(...match[1].split(',').map(value => value.trim()).filter(Boolean));
        }
        if (!directories.length || directories.some(dir => dir.startsWith('/') || dir.split('/').some(part => !part || part === '.' || part === '..'))) {
          throw new Error('Le cartelle delle icone in index.theme non sono valide.');
        }
        const root = index.webkitRelativePath.slice(0, -'index.theme'.length);
        const allowed = new Set(directories.map(dir => root + dir));
        const candidates = {
          folder:['folder'], home:['user-home','folder-home'], browser:['internet-web-browser','firefox','web-browser'],
          terminal:['utilities-terminal','org.kde.konsole','terminal'], menu:['view-applications','start-here','applications-system']
        };
        const selected = {};
        for (const [key, names] of Object.entries(candidates)) {
          const matches = all.filter(file => {
            const path = file.webkitRelativePath;
            const slash = path.lastIndexOf('/');
            if (!allowed.has(path.slice(0, slash)) || file.size > 4 * 1024 * 1024) return false;
            return names.some(name => ['svg','png'].some(ext => path.slice(slash + 1) === name + '.' + ext));
          });
          matches.sort((a, b) => {
            const score = file => {
              const name = file.webkitRelativePath.split('/').pop();
              const priority = names.findIndex(candidate => name === candidate + '.svg' || name === candidate + '.png');
              return priority * 100 + (file.webkitRelativePath.includes('/scalable/') ? 0 : 10) + (name.endsWith('.svg') ? 0 : 1);
            };
            return score(a) - score(b) || a.webkitRelativePath.localeCompare(b.webkitRelativePath);
          });
          if (matches.length) selected[key] = matches[0];
        }
        if (!Object.keys(selected).length) throw new Error('Nessuna icona desktop compatibile trovata nelle cartelle del tema.');
        for (const url of Object.values(this.localIconURLs)) URL.revokeObjectURL(url);
        this.localIconURLs = Object.fromEntries(Object.entries(selected).map(([key, file]) => [key, URL.createObjectURL(file)]));
        const names = Object.fromEntries(Object.keys(selected).map(key => [key, key]));
        const label = root.split('/').filter(Boolean).pop() || 'Tema locale';
        this.iconSets = this.iconSets.filter(set => set.id !== 'local-preview');
        this.iconSets.unshift({id:'local-preview', name:label, description:'Anteprima della cartella locale', provider:'Locale', license:'', local:true});
        this.iconPreviews['local-preview'] = names;
        this.localIconFiles = all;
        this.previewIconSet = 'local-preview';
        this.previewIcons = names;
      } catch (error) { this.notify(error.message); }
      finally { this.busyIconPreview = false; if (this.$refs?.localIcons) this.$refs.localIcons.value = ''; }
    },
    async loadIconPreviews() {
      const queue = this.iconSets.filter(set => !this.iconPreviews[set.id] && !this.iconPreviewErrors[set.id]);
      const worker = async () => {
        while (queue.length) {
          const set = queue.shift();
          try { await this.ensureIconPreview(set); } catch (_) {}
        }
      };
      await Promise.all([worker(), worker(), worker()]);
    },
    async ensureIconPreview(set) {
      if (this.iconPreviews[set.id]) return this.iconPreviews[set.id];
      if (this.iconPreviewRequests[set.id]) return this.iconPreviewRequests[set.id];
      const request = (async () => {
        const icons = set.bundled ? Object.fromEntries(['folder','home','browser','terminal','menu'].map(key => [key, key])) :
          (await this.request('/api/icon-sets/' + encodeURIComponent(set.id) + '/preview', {signal:AbortSignal.timeout(18000)})).icons;
        await Promise.all(['folder','browser','terminal','menu'].map(async key => {
          const response = await fetch(this.iconURL(set.id, icons[key]), {signal:AbortSignal.timeout(18000)});
          if (!response.ok) throw new Error('Anteprima non disponibile.');
        }));
        this.iconPreviews[set.id] = icons;
        delete this.iconPreviewErrors[set.id];
        return icons;
      })();
      this.iconPreviewRequests[set.id] = request;
      try { return await request; }
      catch (error) { this.iconPreviewErrors[set.id] = true; throw error; }
      finally { delete this.iconPreviewRequests[set.id]; }
    },
    iconURL(set, name) {
      if (set === 'local-preview') return this.localIconURLs[name] || '';
      if (!/^[a-z0-9]+(?:-[a-z0-9]+)*$/.test(set || '') || !/^[a-z0-9]+(?:-[a-z0-9]+)*$/.test(name || '')) return '';
      if (this.iconSets.some(item => item.id === set && item.imported)) return `/api/import-icons/${set}/${name}`;
      if (this.iconSets.some(item => item.id === set && item.bundled)) return `/icon-sets/${set}/${name}.svg`;
      return `/api/icon-sets/${set}/icons/${name}`;
    },
    isFullColorIcon(set) {
      return set === 'local-preview' || this.iconSets.some(item => item.id === set && item.imported);
    },
    iconStyle(set, name) {
      const path = this.iconURL(set, name);
      if (!path) return {};
      const url = `url('${path}')`;
      if (this.isFullColorIcon(set)) return {backgroundImage:url, backgroundColor:'transparent'};
      return {maskImage:url, webkitMaskImage:url, backgroundColor:this.themeConfig.accent};
    },
    async previewSet(set) {
      this.busyIconPreview = true;
      try {
        const icons = await this.ensureIconPreview(set);
        if (set.imported) await this.checkImportedIcons(set.id, icons);
        this.previewIconSet = set.id;
        this.previewIcons = icons;
      } catch (error) { this.notify(error.message || 'Anteprima non disponibile. Controlla la connessione e riprova.'); }
      finally { this.busyIconPreview = false; }
    },
    async checkImportedIcons(id, icons) {
      const key = Object.keys(icons)[0];
      if (!key) throw new Error('Il set importato non contiene anteprime.');
      const response = await fetch(this.iconURL(id, icons[key]), {signal:AbortSignal.timeout(10000)});
      if (!response.ok) throw new Error('Il set importato non è più disponibile. Importalo di nuovo.');
    },
    showImportedIcons(result) {
      this.iconSets.unshift(result.set);
      this.iconPreviews[result.set.id] = result.icons;
      this.previewIconSet = result.set.id;
      this.previewIcons = result.icons;
    },
    async importIconURL() {
      if (!this.iconDownloadURL.trim()) { this.notify('Inserisci il link diretto al pacchetto.'); return; }
      this.busyIconDownload = true;
      try {
        const result = await this.request('/api/import-icons/url', {method:'POST', signal:AbortSignal.timeout(85000), headers:{'Content-Type':'application/json'}, body:JSON.stringify({url:this.iconDownloadURL.trim()})});
        this.showImportedIcons(result);
        this.iconDownloadURL = '';
        this.notify('Pacchetto verificato. Controlla l’anteprima e scegli Usa questo set.');
      } catch (error) { this.notify(error.name === 'TimeoutError' ? 'Download scaduto. Riprova.' : error.message); }
      finally { this.busyIconDownload = false; }
    },
    async prepareIcons() {
      if (!this.previewIconSet) return;
      const id = this.previewIconSet;
      const set = this.iconSets.find(item => item.id === id);
      if (set?.imported) {
        this.busyIconDownload = true;
        try {
          await this.checkImportedIcons(id, this.previewIcons);
          this.themeConfig.iconSet = id;
          this.notify('Set incluso nel pacchetto.');
        } catch (error) { this.notify(error.message); }
        finally { this.busyIconDownload = false; }
        return;
      }
      if (set?.local) {
        this.busyIconDownload = true;
        try {
          const form = new FormData();
          for (const file of this.localIconFiles) form.append('files', file, file.webkitRelativePath);
          const result = await this.request('/api/import-icons/folder', {method:'POST', body:form, signal:AbortSignal.timeout(85000)});
          this.showImportedIcons(result);
          this.themeConfig.iconSet = result.set.id;
          this.notify('Cartella verificata e pronta per il pacchetto.');
        } catch (error) { this.notify(error.name === 'TimeoutError' ? 'Caricamento scaduto. Riprova.' : error.message); }
        finally { this.busyIconDownload = false; }
        return;
      }
      if (set?.bundled) { this.themeConfig.iconSet = id; this.notify('Set incluso nel pacchetto.'); return; }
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
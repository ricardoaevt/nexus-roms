<script>
  import { onMount } from 'svelte';
  import appIcon from './assets/images/app-icon.png';
  import { EventsOn } from '../wailsjs/runtime/runtime';
  import {
    StartScraping,
    PauseScraping,
    ResumeScraping,
    StopScraping,
    SelectDirectory,
    SaveAPICredentials,
    GetAPICredentials,
    SaveConfigValue,
    GetConfigValue,
    ApplyRenaming,
    CheckPreviousSession
  } from '../wailsjs/go/main/App';

  // The working surface of direction 02: a rail with the sections on the
  // left, the work area with its top bar, and the results with the
  // inspector of the selected file on the right. The palette is the one of
  // direction 10.
  let activeTab = 'scan';
  let progress = { total: 0, processed: 0, current_file: '', proposed_name: '', status: 'idle' };
  let logs = [];
  let rootPath = '';
  let matchedFiles = [];
  let selectedAll = true;

  // The row the inspector shows. It is not the selection of the checkboxes:
  // the checkboxes say which files are going to be renamed, this one says
  // which file is being inspected.
  let inspectedId = null;

  // Modal of the previous session
  let showSessionModal = false;
  let sessionInfo = null; // { found, status, total_files, done_files, failed_files }
  let isScraping = false;

  // Config fields
  let screenScraperUser = '';
  let screenScraperPass = '';
  let tgdbApiKey = '';
  // La URL base no tiene campo visible en el formulario: se carga junto a las
  // credenciales y se vuelve a enviar al guardar, para no borrarla.
  let ssBaseUrl = '';
  let tgdbBaseUrl = '';
  let namingTemplate = '{Name} ({Region})';
  let workerCount = 4;
  let requestsPerSecond = 4;
  let maxAttempts = 3;
  let quotaLimitScreenscraper = 0;
  let quotaLimitTheGamesDB = 0;
  let ssSearchByHash = true;
  let ssSearchByName = true;
  let ssActive = true;
  let tgdbSearchByHash = true;
  let tgdbSearchByName = true;
  let tgdbActive = false;

  let searchByHash = true;
  let searchByName = true;

  let apiCounts = {};

  // View state of the work area: the search text, the state filter, the
  // sort order and the open state of the log drawer.
  let query = '';
  let activeFilter = 'all';
  let sortKey = 'original';
  let sortDir = 1;
  let logOpen = false;

  onMount(async () => {
    EventsOn('progress', (data) => {
      progress = data;
      if (data.api_counts) {
        for (let provider in data.api_counts) {
          apiCounts[provider] = { Count: data.api_counts[provider] };
        }
        apiCounts = { ...apiCounts }; // Trigger Svelte reactivity
      }
      if (data.message) {
        addLog(`${data.current_file}: ${data.message}`, data.status === 'error' ? 'error' : 'info');
      }
      if (data.proposed_name) {
        matchedFiles = [{ id: data.id, original: data.current_file, proposed: data.proposed_name, selected: true }, ...matchedFiles.slice(0, 49)];
      }
      if (data.status === 'error' ) {
          addLog(`Error: ${data.current_file}`, 'error');
      }
      if (data.status === 'completed') {
          addLog('Scan finished successfully', 'success');
      }
      if (data.status === 'stopped') {
          addLog('Scan stopped.', 'info');
      }
      // The three final states (completed, stopped and error) release the
      // interface by the same path: if the flag stayed active, the folder
      // button would stay disabled and no new scan could be started.
      if (data.status === 'completed' || data.status === 'stopped' || data.status === 'error') {
          isScraping = false;
      }
    });

    try {
      const ssCreds = await GetAPICredentials('screenscraper');
      if (ssCreds) {
        screenScraperUser = ssCreds.Username;
        screenScraperPass = ssCreds.Password;
        ssBaseUrl = ssCreds.BaseURL || '';
        ssActive = ssCreds.IsActive;
        ssSearchByHash = ssCreds.SearchByHash;
        ssSearchByName = ssCreds.SearchByName;
      }

      const tgdb = await GetAPICredentials('thegamesdb');
      if (tgdb) {
        tgdbApiKey = tgdb.APIKey;
        tgdbBaseUrl = tgdb.BaseURL || '';
        tgdbActive = tgdb.IsActive;
        tgdbSearchByHash = tgdb.SearchByHash;
        tgdbSearchByName = tgdb.SearchByName;
      }

      namingTemplate = await GetConfigValue('naming_template', '{Name} ({Region})');
      workerCount = readNumberSetting(await GetConfigValue('worker_count', '4'), 4, 1);
      requestsPerSecond = readNumberSetting(await GetConfigValue('requests_per_second', '4'), 4);
      maxAttempts = readNumberSetting(await GetConfigValue('max_attempts', '3'), 3);
      quotaLimitScreenscraper = readNumberSetting(await GetConfigValue('quota_limit_screenscraper', '0'), 0);
      quotaLimitTheGamesDB = readNumberSetting(await GetConfigValue('quota_limit_thegamesdb', '0'), 0);
      searchByHash = (await GetConfigValue('search_by_hash', 'true')) === 'true';
      searchByName = (await GetConfigValue('search_by_name', 'true')) === 'true';

      await refreshAPICounts();
      console.log("API Counts Initialized:", apiCounts);

    } catch (e) {
      console.log("Initialization: Some defaults used");
    }
  });

  // The search field is reachable with the keyboard, as in direction 03.
  onMount(() => {
    const onKey = (e) => {
      if ((e.metaKey || e.ctrlKey) && (e.key === 'k' || e.key === 'K')) {
        e.preventDefault();
        const field = document.getElementById('search');
        if (field) {
          field.focus();
          field.select();
        }
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  });

  function addLog(msg, type = 'info') {
    logs = [{ msg, type, time: new Date().toLocaleTimeString() }, ...logs.slice(0, 99)];
  }

  async function handleSelectDir() {
    const result = await SelectDirectory();
    if (result) {
      rootPath = result;
      addLog(`Folder selected: ${rootPath}`, 'success');
    }
  }

  async function start() {
    if (!rootPath) {
      addLog('Error: select a folder first', 'error');
      return;
    }
    // Check whether there is a previous session for this path
    try {
      const prev = await CheckPreviousSession(rootPath);
      if (prev && prev.found) {
        sessionInfo = prev;
        showSessionModal = true;
        return; // Esperar decision del usuario en el modal
      }
    } catch (_) {}
    await launchScraping(false);
  }

  async function launchScraping(forceRestart) {
    if (isScraping) return;
    isScraping = true;
    showSessionModal = false;
    matchedFiles = []; // ALWAYS clear the table before a new scan
    inspectedId = null;
    try {
      const msg = forceRestart
        ? 'Starting a new session from scratch…'
        : (sessionInfo?.status === 'completed' ? 'Starting a new scan…' : 'Resuming the previous session…');
      addLog(msg, 'info');
      await StartScraping(rootPath, forceRestart);
    } catch (e) {
      addLog(`Fatal error: ${e}`, 'error');
      isScraping = false;
    }
  }

  // readNumberSetting turns a configuration value into a number for the form.
  // A missing or invalid value keeps the default, so a typo in the database
  // never reaches the form as garbage.
  function readNumberSetting(raw, fallback, min = 0) {
    const parsed = parseInt(raw, 10);
    if (Number.isNaN(parsed) || parsed < min) {
      return fallback;
    }
    return parsed;
  }

  // saveNumberSetting stores a numeric setting.
  // An empty field keeps the default value of the key, and an invalid value is
  // never stored: the problem is reported in the log instead.
  async function saveNumberSetting(key, label, value, fallback, min = 0) {
    if (value === undefined || value === null || value === '') {
      await SaveConfigValue(key, String(fallback));
      addLog(`${label} is empty: the default value (${fallback}) is applied`, 'warning');
      return true;
    }
    const parsed = Number(value);
    if (!Number.isInteger(parsed) || parsed < min) {
      addLog(`Invalid value in "${label}": it must be an integer greater than or equal to ${min}`, 'error');
      return false;
    }
    await SaveConfigValue(key, String(parsed));
    return true;
  }

  async function saveConfig() {
    try {
      await SaveAPICredentials('screenscraper', screenScraperUser, screenScraperPass, '', ssBaseUrl, ssSearchByHash, ssSearchByName, ssActive);
      await SaveAPICredentials('thegamesdb', '', '', tgdbApiKey, tgdbBaseUrl, tgdbSearchByHash, tgdbSearchByName, tgdbActive);

      await SaveConfigValue('naming_template', namingTemplate);
      await SaveConfigValue('search_by_hash', String(searchByHash));
      await SaveConfigValue('search_by_name', String(searchByName));

      const stored = [
        await saveNumberSetting('worker_count', 'Parallel workers', workerCount, 4, 1),
        await saveNumberSetting('requests_per_second', 'Requests per second', requestsPerSecond, 4),
        await saveNumberSetting('max_attempts', 'Attempts per file', maxAttempts, 3),
        await saveNumberSetting('quota_limit_screenscraper', 'ScreenScraper monthly quota', quotaLimitScreenscraper, 0),
        await saveNumberSetting('quota_limit_thegamesdb', 'TheGamesDB monthly quota', quotaLimitTheGamesDB, 0)
      ];

      if (stored.every(Boolean)) {
        addLog('Configuration saved successfully', 'success');
      } else {
        addLog('Configuration saved with errors: check the flagged values', 'error');
      }
      await refreshAPICounts();
    } catch (e) {
      addLog(`Error while saving the configuration: ${e}`, 'error');
    }
  }

  async function refreshAPICounts() {
    const ssTracker = await GetConfigValue('api_tracker_screenscraper', '{}');
    try {
      if (ssTracker) apiCounts['screenscraper'] = JSON.parse(ssTracker);
    } catch(e){}

    const tgdbTracker = await GetConfigValue('api_tracker_thegamesdb', '{}');
    try {
      if (tgdbTracker) apiCounts['thegamesdb'] = JSON.parse(tgdbTracker);
    } catch(e){}

    apiCounts = { ...apiCounts };
  }

  function pause() { PauseScraping(); addLog('Scan paused'); }
  function resume() { ResumeScraping(); addLog('Scan resumed'); }
  function stop() { StopScraping(); addLog('Scan stopped'); }

  function toggleAll() {
    matchedFiles = matchedFiles.map(f => ({ ...f, selected: selectedAll }));
  }

  function clearSelection() {
    matchedFiles = matchedFiles.map(f => ({ ...f, selected: false }));
    selectedAll = false;
    addLog('Selection cleared', 'info');
  }

  let renameErrors = [];
  let showRenameErrorsModal = false;

  async function handleRenameSelected() {
    const selectedIds = matchedFiles.filter(f => f.selected).map(f => f.id);
    if (selectedIds.length === 0) {
      addLog('No files selected to rename', 'warning');
      return;
    }

    try {
      const errors = await ApplyRenaming(selectedIds);

      // The backend reports every failure with the stable id of the row it
      // belongs to (file_id). A failure without id belongs to the operation
      // itself and is not attached to any row. The first failure of a row is
      // the one shown in the table: it is the reason the file was not renamed.
      // An operation-level failure (file_id === 0) means the renaming could
      // not be carried out at all: no row may be shown as renamed then.
      const operationFailed = (errors || []).some(e => !e.file_id);
      const fileFailures = new Map();
      for (const e of errors || []) {
        if (e.file_id > 0 && !fileFailures.has(e.file_id)) {
          fileFailures.set(e.file_id, e);
        }
      }

      matchedFiles = matchedFiles.map(f => {
        if (!selectedIds.includes(f.id)) return f;
        const failure = fileFailures.get(f.id);
        if (failure) {
          // The rename failed: the row keeps a visible failed state, it is
          // never shown as renamed.
          return { ...f, status: 'error', error: failure.reason };
        }
        if (operationFailed) {
          // The operation failed without telling which file: the row is not
          // renamed, it stays as it was so the user can retry it.
          return { ...f, status: 'error', error: 'The rename operation failed' };
        }
        return { ...f, status: 'renamed', selected: false };
      });

      const allErrors = errors || [];
      if (allErrors.length > 0) {
        renameErrors = allErrors;
        showRenameErrorsModal = true;
        addLog(`${allErrors.length} error(s) while renaming`, 'error');
      } else {
        addLog(`Renamed ${selectedIds.length} file(s) successfully`, 'success');
      }

    } catch (e) {
      addLog(`Error while renaming: ${e}`, 'error');
    }
  }

  // ------------------------------------------------------------------ view

  // The engine may be started when nothing is running, and stopped, paused or
  // resumed while it runs. These are the same states the engine had before
  // the redesign.
  $: engineIdle = ['idle', 'stopped', 'completed', 'error'].includes(progress.status);
  $: statusLabel = ({
    idle: 'Idle',
    running: 'Running',
    paused: 'Paused',
    completed: 'Completed',
    stopped: 'Stopped',
    error: 'Error'
  })[progress.status] || 'Idle';
  $: statusClass = progress.status === 'running'
    ? 'is-live'
    : (progress.status === 'paused'
      ? 'is-warn'
      : (progress.status === 'error' ? 'is-err' : (progress.status === 'completed' ? 'is-ok' : 'is-idle')));
  $: percent = progress.total > 0 ? Math.round((progress.processed / progress.total) * 100) : 0;

  // The state of a row: renamed, failed or ready. The word and the icon
  // travel with the colour, so the state is never carried by the colour alone.
  function rowState(file) {
    if (file.status === 'renamed') return { word: 'Renamed', ico: '✓', cls: 'tag-ok' };
    if (file.status === 'error') return { word: 'Failed', ico: '✕', cls: 'tag-err' };
    return { word: 'Ready', ico: '✓', cls: 'tag-ok' };
  }

  function logKind(type) {
    if (type === 'error') return { ico: '✕', word: 'Error' };
    if (type === 'success') return { ico: '✓', word: 'Ok' };
    if (type === 'warning') return { ico: '⚠', word: 'Warning' };
    return { ico: 'ℹ', word: 'Info' };
  }

  $: counts = {
    all: matchedFiles.length,
    ready: matchedFiles.filter(f => !f.status || f.status === 'ready').length,
    conflict: 0,
    failed: matchedFiles.filter(f => f.status === 'error').length,
    renamed: matchedFiles.filter(f => f.status === 'renamed').length
  };

  $: selectedCount = matchedFiles.filter(f => f.selected).length;

  $: visibleFiles = sortFiles(
    matchedFiles
      .filter(f => activeFilter === 'all'
        || (activeFilter === 'ready' && (!f.status || f.status === 'ready'))
        || (activeFilter === 'failed' && f.status === 'error')
        || (activeFilter === 'renamed' && f.status === 'renamed'))
      .filter(f => {
        if (!query) return true;
        const needle = query.trim().toLowerCase();
        if (!needle) return true;
        return (f.original || '').toLowerCase().includes(needle)
          || (f.proposed || '').toLowerCase().includes(needle);
      })
  );

  function sortFiles(list) {
    const sorted = [...list];
    sorted.sort((a, b) => {
      let r = 0;
      if (sortKey === 'proposed') r = (a.proposed || '').localeCompare(b.proposed || '');
      else if (sortKey === 'state') r = rowState(a).word.localeCompare(rowState(b).word);
      else r = (a.original || '').localeCompare(b.original || '');
      return r * sortDir;
    });
    return sorted;
  }

  function toggleSortDir() {
    sortDir = sortDir === 1 ? -1 : 1;
  }

  // The inspector follows the row the user opens. With rows on the table and
  // nothing opened yet, the first one is the one it shows.
  $: inspectedFile = visibleFiles.find(f => f.id === inspectedId) || visibleFiles[0] || null;
  $: inspectedIndex = inspectedFile ? visibleFiles.findIndex(f => f.id === inspectedFile.id) : -1;
  $: inspectedPosition = inspectedIndex >= 0 ? `${inspectedIndex + 1} of ${visibleFiles.length}` : '—';

  // The tokens of the active naming template are real: they come from the
  // configuration. What the backend does not send is the value that each one
  // takes in a file.
  $: templateTokens = [...new Set(((namingTemplate || '').match(/\{[A-Za-z]+\}/g) || []))];

  $: ssCount = apiCounts.screenscraper?.Count || 0;
  $: tgdbCount = apiCounts.thegamesdb?.Count || 0;
  $: ssQuotaPct = quotaLimitScreenscraper > 0 ? Math.min(100, Math.round((ssCount / quotaLimitScreenscraper) * 100)) : 0;
  $: tgdbQuotaPct = quotaLimitTheGamesDB > 0 ? Math.min(100, Math.round((tgdbCount / quotaLimitTheGamesDB) * 100)) : 0;
  $: ssQuotaWarn = quotaLimitScreenscraper > 0 && ssCount >= quotaLimitScreenscraper * 0.8;
  $: tgdbQuotaWarn = quotaLimitTheGamesDB > 0 && tgdbCount >= quotaLimitTheGamesDB * 0.8;
  $: libraryTotal = progress.total > 0 ? progress.total : matchedFiles.length;
</script>

<div class="app">

  <!-- ------------------------------------------------------------ the rail -->
  <nav class="rail" aria-label="Primary sections">
    <div class="rail-brand">
      <span class="rail-mark" aria-hidden="true">
        <img src={appIcon} alt="" />
      </span>
    </div>

    <ul class="rail-nav">
      <li>
        <button class="rail-btn" type="button" aria-current={activeTab === 'scan' ? 'page' : undefined} on:click={() => activeTab = 'scan'}>
          <svg class="rail-ico" width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="9"/><path d="M12 3v3m0 12v3M3 12h3m12 0h3"/><circle cx="12" cy="12" r="3.5"/></svg>
          <span class="rail-label">Scan</span>
        </button>
      </li>
      <li>
        <button class="rail-btn" type="button" aria-current={activeTab === 'results' ? 'page' : undefined} on:click={() => activeTab = 'results'}>
          <svg class="rail-ico" width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3" y="4" width="18" height="16" rx="2"/><path d="M3 10h18M9 10v10"/></svg>
          <span class="rail-label">Results</span>
        </button>
      </li>
    </ul>

    <div class="rail-spacer"></div>
    <div class="rail-divider"></div>

    <ul class="rail-nav">
      <li>
        <button class="rail-btn" type="button" aria-current={activeTab === 'settings' ? 'page' : undefined} on:click={() => activeTab = 'settings'}>
          <svg class="rail-ico" width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12.22 2h-.44a2 2 0 0 0-2 2v.18a2 2 0 0 1-1 1.73l-.43.25a2 2 0 0 1-2 0l-.15-.08a2 2 0 0 0-2.73.73l-.22.38a2 2 0 0 0 .73 2.73l.15.1a2 2 0 0 1 1 1.72v.51a2 2 0 0 1-1 1.74l-.15.09a2 2 0 0 0-.73 2.73l.22.38a2 2 0 0 0 2.73.73l.15-.08a2 2 0 0 1 2 0l.43.25a2 2 0 0 1 1 1.73V20a2 2 0 0 0 2 2h.44a2 2 0 0 0 2-2v-.18a2 2 0 0 1 1-1.73l.43-.25a2 2 0 0 1 2 0l.15.08a2 2 0 0 0 2.73-.73l.22-.39a2 2 0 0 0-.73-2.73l-.15-.08a2 2 0 0 1-1-1.74v-.5a2 2 0 0 1 1-1.74l.15-.09a2 2 0 0 0 .73-2.73l-.22-.38a2 2 0 0 0-2.73-.73l-.15.08a2 2 0 0 1-2 0l-.43-.25a2 2 0 0 1-1-1.73V4a2 2 0 0 0-2-2z"/><circle cx="12" cy="12" r="3"/></svg>
          <span class="rail-label">Settings</span>
        </button>
      </li>
    </ul>
  </nav>

  <!-- --------------------------------------------------------- the work area -->
  <div class="col">

    <header class="topbar">
      <div class="folderwrap">
        <label class="sr-only" for="folder">Source folder</label>
        <input id="folder" class="folder" type="text" readonly value={rootPath} placeholder="Choose a folder…" />
        <button class="btn" type="button" on:click={handleSelectDir} disabled={isScraping} aria-label="Choose the source folder">
          <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M4 20h16a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.93a2 2 0 0 1-1.66-.9l-.82-1.2A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13c0 1.1.9 2 2 2Z"/></svg>
          Choose folder
        </button>
      </div>

      <div class="cmdwrap">
        <form class="command" role="search" on:submit|preventDefault={() => {}}>
          <label class="sr-only" for="search">Search the ROM library</label>
          <svg class="cmd-ico" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="m21 21-4.3-4.3"/><circle cx="11" cy="11" r="7"/></svg>
          <input id="search" class="cmd-input" type="search" autocomplete="off" spellcheck="false"
                 bind:value={query} placeholder="Search the library…"
                 aria-describedby="search-hint" />
          <kbd class="kbd">⌘K</kbd>
        </form>
        <p class="sr-only" id="search-hint">Press Command K to focus the search field. Type to filter the results table.</p>
      </div>

      {#if activeTab === 'results'}
        <!-- In the results workspace the engine controls collapse to a compact
             status: the pill opens the scan workspace, where they are live. -->
        <button class="status is-compact" type="button" on:click={() => activeTab = 'scan'}
                aria-label="Engine {statusLabel.toLowerCase()}, {progress.processed} of {progress.total} files processed. Open the scan workspace to control the engine.">
          <span class="run {statusClass}">
            <span class="sq" aria-hidden="true"></span>
            {statusLabel.toUpperCase()}
          </span>
          <span class="stat mono">{progress.processed} / {progress.total}</span>
          <svg class="chev" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m15 18-6-6 6-6"/></svg>
        </button>
      {:else}
        <div class="status" role="group" aria-label="Engine status">
          <span class="run {statusClass}">
            <span class="sq" aria-hidden="true"></span>
            {statusLabel.toUpperCase()}
          </span>
          <span class="stat mono" aria-label="Files processed">{progress.processed} / {progress.total}</span>
        </div>
      {/if}

      {#if activeTab === 'scan'}
        <div class="engine" role="group" aria-label="Engine controls">
          {#if engineIdle}
            <button class="btn btn-primary" type="button" on:click={start}>
              <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M4.5 16.5c-1.5 1.26-2 5-2 5s3.74-.5 5-2c.71-.84.7-2.13-.09-2.91a2.18 2.18 0 0 0-2.91-.09z"/><path d="m12 15-3-3a22 22 0 0 1 2-3.95A12.88 12.88 0 0 1 22 2c0 2.72-.78 7.5-6 11a22.35 22.35 0 0 1-4 2z"/><path d="M9 12H4s.5-1 1-4c1.5 0 3 .5 3 .5L9 12z"/><path d="M15 6h5s.5 1 1 4c-1.5 0-3-.5-3-.5L15 6z"/></svg>
              Start engine
            </button>
          {:else}
            {#if progress.status === 'paused'}
              <button class="btn btn-warn" type="button" on:click={resume}>
                <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polygon points="5 3 19 12 5 21 5 3"/></svg>
                Resume
              </button>
            {:else}
              <button class="btn btn-warn" type="button" on:click={pause}>
                <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="6" y="4" width="4" height="16"/><rect x="14" y="4" width="4" height="16"/></svg>
                Pause
              </button>
            {/if}
            <button class="btn btn-err" type="button" on:click={stop}>
              <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3" y="3" width="18" height="18" rx="2" ry="2"/></svg>
              Stop
            </button>
          {/if}
        </div>
      {/if}
    </header>

    {#if activeTab === 'settings'}
      <main class="settings">
        <div class="settings-head">
          <h2>Engine configuration</h2>
          <p>Fine-tune the scraping and the renaming strategy.</p>
        </div>

        <div class="settings-body">
          <div class="settings-grid">
            <section class="settings-col" aria-labelledby="providers-title">
              <h3 class="col-title" id="providers-title">Providers</h3>

              <div class="panel">
                <div class="panel-head">
                  <span class="name">ScreenScraper.fr</span>
                  <div class="switches">
                    {#if ssActive}
                      <span class="chip"><span class="chip-key">calls</span><span class="chip-val">{ssCount}</span></span>
                    {/if}
                    <label class="switch">
                      <input type="checkbox" bind:checked={ssActive} />
                      Active
                    </label>
                  </div>
                </div>
                <div class="field">
                  <label class="field-label" for="ss-user">Developer ID</label>
                  <input id="ss-user" type="text" bind:value={screenScraperUser} placeholder="Enter the developer ID" />
                </div>
                <div class="field">
                  <label class="field-label" for="ss-pass">API token</label>
                  <input id="ss-pass" type="password" bind:value={screenScraperPass} placeholder="••••••••••••" />
                </div>
                <div class="switches">
                  <label class="switch">
                    <input type="checkbox" bind:checked={ssSearchByHash} />
                    Search by hash
                  </label>
                  <label class="switch">
                    <input type="checkbox" bind:checked={ssSearchByName} />
                    Search by name
                  </label>
                </div>
              </div>

              <div class="panel">
                <div class="panel-head">
                  <span class="name">TheGamesDB.net</span>
                  <label class="switch">
                    <input type="checkbox" bind:checked={tgdbActive} />
                    Active
                  </label>
                </div>
                <div class="field">
                  <label class="field-label" for="tgdb-key">API key</label>
                  <input id="tgdb-key" type="password" bind:value={tgdbApiKey} placeholder="Enter the API key" />
                </div>
                <div class="switches">
                  <label class="switch">
                    <input type="checkbox" bind:checked={tgdbSearchByHash} />
                    Search by hash
                  </label>
                  <label class="switch">
                    <input type="checkbox" bind:checked={tgdbSearchByName} />
                    Search by name
                  </label>
                </div>
              </div>
            </section>

            <section class="settings-col" aria-labelledby="engine-title">
              <h3 class="col-title" id="engine-title">Engine settings</h3>

              <div class="panel">
                <div class="field">
                  <label class="field-label" for="naming-template">Naming template</label>
                  <input id="naming-template" type="text" bind:value={namingTemplate} placeholder="{'{Name} ({Region}) {Year}'}" />
                  <p class="field-hint">
                    <span class="tok">Base:</span> {'{Name}'} &nbsp;{'{Region}'} &nbsp;{'{Languages}'} &nbsp;{'{Year}'}<br>
                    <span class="tok">Extra:</span> {'{Company}'} &nbsp;{'{Developer}'} &nbsp;{'{Genre}'} &nbsp;{'{Players}'} &nbsp;{'{Rating}'} &nbsp;{'{RomType}'} &nbsp;{'{Hash}'}
                  </p>
                </div>
                <div class="field">
                  <label class="field-label" for="worker-count">Parallel workers (CPU / IO)</label>
                  <input id="worker-count" type="number" bind:value={workerCount} min="1" max="16" />
                  <p class="field-hint">How many files are processed at the same time (1 to 16).</p>
                </div>
              </div>

              <div class="panel">
                <h3 class="col-title">Network and quotas</h3>

                <div class="quota-block" role="group" aria-label="Provider quota this month">
                  <p class="quota-row">
                    <span class="q-name">ScreenScraper</span>
                    <span class="q-val mono">{ssCount} / {quotaLimitScreenscraper > 0 ? quotaLimitScreenscraper : '∞'}</span>
                    <span class="q-bar" aria-hidden="true"><span class:warn={ssQuotaWarn} style="width: {ssQuotaPct}%"></span></span>
                  </p>
                  <p class="quota-row">
                    <span class="q-name">TheGamesDB</span>
                    <span class="q-val mono">{tgdbCount} / {quotaLimitTheGamesDB > 0 ? quotaLimitTheGamesDB : '∞'}</span>
                    <span class="q-bar" aria-hidden="true"><span class:warn={tgdbQuotaWarn} style="width: {tgdbQuotaPct}%"></span></span>
                  </p>
                </div>

                <div class="field">
                  <label class="field-label" for="rps">Requests per second</label>
                  <input id="rps" type="number" bind:value={requestsPerSecond} min="0" step="1" />
                  <p class="field-hint">Global limit of requests to the providers (0 = no limit).</p>
                </div>

                <div class="field">
                  <label class="field-label" for="attempts">Attempts per file</label>
                  <input id="attempts" type="number" bind:value={maxAttempts} min="0" step="1" />
                  <p class="field-hint">Processing attempts per file before it is left aside when the scan resumes (0 = no limit).</p>
                </div>

                <div class="field">
                  <label class="field-label" for="quota-ss">ScreenScraper monthly quota</label>
                  <input id="quota-ss" type="number" bind:value={quotaLimitScreenscraper} min="0" step="1" />
                  <p class="field-hint">Maximum of monthly requests to ScreenScraper (0 = no limit).</p>
                </div>

                <div class="field">
                  <label class="field-label" for="quota-tgdb">TheGamesDB monthly quota</label>
                  <input id="quota-tgdb" type="number" bind:value={quotaLimitTheGamesDB} min="0" step="1" />
                  <p class="field-hint">Maximum of monthly requests to TheGamesDB (0 = no limit).</p>
                </div>
              </div>
            </section>
          </div>
        </div>

        <div class="settings-footer">
          <button class="btn btn-primary" type="button" on:click={saveConfig}>
            <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M19 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11l5 5v11a2 2 0 0 1-2 2z"/><polyline points="17 21 17 13 7 13 7 21"/><path d="M7 3v5h8"/></svg>
            Save changes
          </button>
          <p class="footer-note">The credentials, the naming template and the limits are stored with the configuration of the engine.</p>
        </div>
      </main>
    {:else}
      <div class="workspace">

        <main class="results" aria-labelledby="results-title">
          <div class="results-head">
            <h1 class="results-title" id="results-title">{activeTab === 'scan' ? 'Scan' : 'Results'}</h1>
            <p class="results-sub">
              {#if activeTab === 'scan'}
                {statusLabel} · {progress.processed} of {progress.total} processed · {percent}%
              {:else}
                {counts.all} matches · {libraryTotal} files in library
              {/if}
            </p>
            <div class="spacer"></div>
            <div class="sortwrap">
              <label class="sortlabel" for="sort">Sort</label>
              <select class="sort" id="sort" bind:value={sortKey}>
                <option value="original">Original file (A → Z)</option>
                <option value="proposed">Proposed name (A → Z)</option>
                <option value="state">State</option>
              </select>
              <button class="btn btn-quiet btn-small" type="button" on:click={toggleSortDir}
                      aria-label="Sort direction: {sortDir === 1 ? 'ascending' : 'descending'}" aria-pressed={sortDir === -1}>
                {sortDir === 1 ? '↑' : '↓'}
              </button>
            </div>
          </div>

          <div class="filterbar">
            <div class="filters" role="group" aria-label="Filter the results by state">
              <button class="chip" type="button" aria-pressed={activeFilter === 'all'} on:click={() => activeFilter = 'all'}>
                <span class="chip-val">All</span>
                <span class="mono" aria-label="{counts.all} results">{counts.all}</span>
              </button>
              <button class="chip" type="button" aria-pressed={activeFilter === 'ready'} on:click={() => activeFilter = 'ready'}>
                <span class="chip-val">Ready</span>
                <span class="mono" aria-label="{counts.ready} ready results">{counts.ready}</span>
              </button>
              <button class="chip" type="button" aria-pressed={activeFilter === 'conflict'} on:click={() => activeFilter = 'conflict'}>
                <span class="chip-val">Conflict</span>
                <span class="mono" aria-label="{counts.conflict} conflicting results">{counts.conflict}</span>
              </button>
              <button class="chip" type="button" aria-pressed={activeFilter === 'failed'} on:click={() => activeFilter = 'failed'}>
                <span class="chip-val">Failed</span>
                <span class="mono" aria-label="{counts.failed} failed results">{counts.failed}</span>
              </button>
              <button class="chip" type="button" aria-pressed={activeFilter === 'renamed'} on:click={() => activeFilter = 'renamed'}>
                <span class="chip-val">Renamed</span>
                <span class="mono" aria-label="{counts.renamed} renamed results">{counts.renamed}</span>
              </button>
            </div>

            <div class="filter-right">
              <span class="selcount" class:is-focus={activeTab === 'results'}
                    aria-live="polite" aria-label="{selectedCount} files selected for renaming">
                {selectedCount} selected
              </span>
              <button class="btn btn-quiet btn-small" type="button" on:click={clearSelection} disabled={selectedCount === 0}>
                Clear selection
              </button>
              <button class="btn btn-primary" type="button" on:click={handleRenameSelected} disabled={matchedFiles.length === 0}>
                <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 20h9"/><path d="M16.5 3.5a2.121 2.121 0 0 1 3 3L7 19l-4 1 1-4L16.5 3.5z"/></svg>
                Rename selected
              </button>
            </div>
          </div>

          <div class="table-wrap">
            <table class="results">
              <caption>
                Identified ROM files with the original filename, the proposed name built with the active naming template and the state of every row. The row that is open is the one the inspector shows.
              </caption>
              <colgroup>
                <col style="width:36px"><col style="width:26%"><col style="width:26%"><col style="width:84px">
                <col style="width:60px"><col style="width:96px"><col style="width:88px"><col style="width:116px">
              </colgroup>
              <thead>
                <tr>
                  <th scope="col"><input type="checkbox" bind:checked={selectedAll} on:change={toggleAll} aria-label="Select every renameable result"></th>
                  <th scope="col">Original file</th>
                  <th scope="col">
                    Proposed name
                    <span class="th-hint">{namingTemplate}</span>
                  </th>
                  <th scope="col">Platform</th>
                  <th scope="col" style="text-align:right">Year</th>
                  <th scope="col">Provider</th>
                  <th scope="col" style="text-align:right">Confidence</th>
                  <th scope="col">State</th>
                </tr>
              </thead>
              <tbody>
                {#each visibleFiles as match}
                  <tr class={inspectedFile && match.id === inspectedFile.id ? 'is-active' : ''}
                      class:is-error={match.status === 'error'}
                      class:is-renamed={match.status === 'renamed'}>
                    <td class="c-sel">
                      <input type="checkbox" bind:checked={match.selected} disabled={match.status === 'renamed'}
                             aria-label="Select {match.original}" />
                    </td>
                    <td class="c-orig">
                      <button class="row-open" type="button" on:click={() => inspectedId = match.id}
                              title={match.original}
                              aria-current={inspectedFile && match.id === inspectedFile.id ? 'true' : undefined}
                              aria-label="Inspect {match.original}">
                        {match.original}
                      </button>
                    </td>
                    <td class="c-prop">
                      <input class="pn" type="text" readonly aria-readonly="true" value={match.proposed || ''}
                             aria-label="Proposed name for {match.original}, read only" />
                      {#if match.status === 'error'}
                        <span class="note"><span aria-hidden="true">✕</span> {match.error}</span>
                      {/if}
                    </td>
                    <td class="c-empty" aria-label="Platform not reported">—</td>
                    <td class="c-year c-empty" aria-label="Year not reported">—</td>
                    <td class="c-prov c-empty" aria-label="Provider not reported">—</td>
                    <td><span class="conf"><span class="mono num c-empty" aria-label="Confidence not reported">—</span></span></td>
                    <td>
                      <span class="tag {rowState(match).cls}">
                        <span class="ico" aria-hidden="true">{rowState(match).ico}</span>
                        {rowState(match).word}
                      </span>
                    </td>
                  </tr>
                {/each}
                {#if visibleFiles.length === 0}
                  <tr>
                    <td colspan="8" class="empty-cell">
                      {matchedFiles.length === 0 ? 'NO MATCHES FOUND YET' : 'NO RESULTS FOR THIS FILTER'}
                    </td>
                  </tr>
                {:else}
                  <tr class="load-band">
                    <td colspan="8">
                      <span class="load-inner">
                        <span>Platform, year, provider and confidence are not reported by the engine yet.</span>
                        <span class="mono">{progress.processed} / {progress.total} processed</span>
                      </span>
                      <span class="load-note">The list grows as the engine finishes — rename the selected rows once the scan is done.</span>
                    </td>
                  </tr>
                {/if}
              </tbody>
            </table>
          </div>

          <section class="logdrawer" aria-label="Activity log">
            <div class="drawer-head">
              <button class="drawer-toggle" type="button" aria-expanded={logOpen} aria-controls="log-stream" on:click={() => logOpen = !logOpen}>
                <span class="caret" aria-hidden="true">▸</span>
                Activity log
                <span class="count">{logs.length}</span>
              </button>
              <div class="drawer-preview">
                {#each logs.slice(0, 2) as log}
                  <div class="log-item">
                    <span class="log-time">[{log.time}]</span>
                    <span class="log-msg-{log.type}">
                      <span class="log-kind log-kind-{log.type}" aria-hidden="true">{logKind(log.type).ico}</span>
                      <span class="sr-only">{logKind(log.type).word}: </span>{log.msg}
                    </span>
                  </div>
                {/each}
                {#if logs.length === 0}
                  <div class="log-item"><span class="log-time">—</span><span class="log-msg-info">No activity yet.</span></div>
                {/if}
              </div>
            </div>
            <div class="logstream" id="log-stream" hidden={!logOpen}>
              {#each logs as log}
                <div class="log-item">
                  <span class="log-time">[{log.time}]</span>
                  <span class="log-msg-{log.type}">
                    <span class="log-kind log-kind-{log.type}" aria-hidden="true">{logKind(log.type).ico}</span>
                    <span class="sr-only">{logKind(log.type).word}: </span>{log.msg}
                  </span>
                </div>
              {/each}
            </div>
          </section>
        </main>

        <!-- ------------------------------------------------------ inspector -->
        <aside class="inspector" aria-labelledby="inspector-title">
          <div class="inspector-head">
            <h2 class="panel-title" id="inspector-title">Inspector</h2>
            <span class="inspector-count">{inspectedPosition}</span>
          </div>

          <div class="inspector-body">
            {#if activeTab === 'scan'}
              <section class="ipanel" aria-labelledby="live-title">
                <h3 class="panel-title" id="live-title">Live run</h3>
                <span class="meter" role="progressbar" aria-label="Files processed in this session"
                      aria-valuemin="0" aria-valuemax={progress.total || 0} aria-valuenow={progress.processed}>
                  <span style="width: {percent}%"></span>
                </span>
                <p class="meter-legend">
                  <span class="meter-value mono">{progress.processed} / {progress.total}</span>
                  <span class="meter-note">{percent}% complete</span>
                </p>
                <p class="live-file">
                  <span class="k">Current file</span>
                  <span class="mono">{progress.current_file || 'Awaiting transmission…'}</span>
                </p>
              </section>
            {/if}

            {#if inspectedFile}
              <div class="cover-row">
                <div class="cover">
                  <svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3" y="3" width="18" height="18" rx="2"/><circle cx="9" cy="9" r="2"/><path d="m21 15-3.09-3.09a2 2 0 0 0-2.82 0L6 21"/></svg>
                  <span>No cover art</span>
                </div>
                <div class="cover-meta">
                  <p class="rom-title"><span class="k">Title</span><span class="na">Not available yet</span></p>
                  <p class="rom-sub"><span class="k">Platform · region · year</span><span class="na">Not available yet</span></p>
                  <p class="rom-file"><span class="k">File</span><span class="mono">{inspectedFile.original}</span></p>
                  <span class="tag {rowState(inspectedFile).cls} rom-state">
                    <span class="ico" aria-hidden="true">{rowState(inspectedFile).ico}</span>
                    {rowState(inspectedFile).word}
                  </span>
                </div>
              </div>

              <dl class="facts">
                <div class="fact"><dt>Developer</dt><dd class="na">Not available yet</dd></div>
                <div class="fact"><dt>Genre</dt><dd class="na">Not available yet</dd></div>
                <div class="fact"><dt>Players</dt><dd class="na">Not available yet</dd></div>
                <div class="fact"><dt>Rating</dt><dd class="na">Not available yet</dd></div>
              </dl>
              <p class="unavail">The backend does not send the developer, the genre, the players or the rating of a file yet.</p>

              <section class="ipanel" aria-labelledby="source-title">
                <h3 class="panel-title" id="source-title">Source</h3>
                <p class="fact-line"><span class="k">Provider</span><span class="na">Not available yet</span></p>
                <p class="fact-line"><span class="k">Matched by</span><span class="na">Not available yet</span></p>
                <span class="meter" role="img" aria-label="Confidence: not reported by the backend yet">
                  <span style="width: 0%"></span>
                </span>
                <p class="meter-legend">
                  <span class="meter-value na">Not available yet</span>
                  <span class="meter-note">confidence</span>
                </p>
                <p class="fact-line"><span class="k">Hash</span><span class="na">Not available yet</span></p>
                <p class="unavail">The backend does not send the provider, the match method, the confidence or the hash of a file yet.</p>
              </section>

              <section class="ipanel" aria-labelledby="quota-title">
                <h3 class="panel-title" id="quota-title">Provider quota this month</h3>
                <p class="quota-row">
                  <span class="q-name">ScreenScraper</span>
                  <span class="q-val mono">{ssCount} / {quotaLimitScreenscraper > 0 ? quotaLimitScreenscraper : '∞'}</span>
                  <span class="q-bar" aria-hidden="true"><span class:warn={ssQuotaWarn} style="width: {ssQuotaPct}%"></span></span>
                </p>
                <p class="quota-row">
                  <span class="q-name">TheGamesDB</span>
                  <span class="q-val mono">{tgdbCount} / {quotaLimitTheGamesDB > 0 ? quotaLimitTheGamesDB : '∞'}</span>
                  <span class="q-bar" aria-hidden="true"><span class:warn={tgdbQuotaWarn} style="width: {tgdbQuotaPct}%"></span></span>
                </p>
              </section>

              <section class="ipanel" aria-labelledby="name-title">
                <h3 class="panel-title" id="name-title">Proposed name</h3>
                <p class="preview"><span class="k">Result</span>{inspectedFile.proposed || '—'}</p>
                <p class="token-line">
                  <span class="tok-label">Template</span>
                  <span class="tok">{namingTemplate || '—'}</span>
                </p>
                <p class="token-line">
                  <span class="tok-label">Tokens</span>
                  {#each templateTokens as token}
                    <span class="tok">{token}</span>
                  {/each}
                </p>
                <p class="unavail">The tokens come from the active naming template. The backend does not send the value that each token takes in a file yet.</p>
              </section>
            {:else}
              <p class="inspector-empty">There is no file to inspect yet. Open a row of the results and its details appear here.</p>
            {/if}
          </div>
        </aside>

      </div>
    {/if}
  </div>
</div>

<!-- Modal: previous session detected -->
{#if showSessionModal && sessionInfo}
<div class="modal-backdrop" role="dialog" aria-modal="true" aria-labelledby="session-modal-title" tabindex="-1"
     on:click|self={() => showSessionModal = false} on:keydown|self={(e) => e.key === 'Escape' && (showSessionModal = false)}>
  <div class="modal-box">
    <div class="modal-head">
      {#if sessionInfo.status === 'completed'}
        <svg class="modal-ico ok" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M22 11.08V12a10 10 0 1 1-5.93-9.14"/><polyline points="22 4 12 14.01 9 11.01"/></svg>
        <h2 id="session-modal-title">Previous scan completed</h2>
      {:else}
        <svg class="modal-ico warn" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="10"/><line x1="12" y1="8" x2="12" y2="12"/><line x1="12" y1="16" x2="12.01" y2="16"/></svg>
        <h2 id="session-modal-title">Previous session incomplete</h2>
      {/if}
    </div>

    <p class="modal-text">
      {#if sessionInfo.status === 'completed'}
        This folder was already scanned completely. Do you want to start a new scan?
      {:else}
        This folder has a scan in progress. Do you want to continue where it stopped or to start from scratch?
      {/if}
    </p>

    <div class="modal-facts">
      <div class="modal-fact">
        <span class="k">Status</span>
        <span class="v">{sessionInfo.status}</span>
      </div>
      <div class="modal-fact">
        <span class="k">Total files</span>
        <span class="v">{sessionInfo.total_files}</span>
      </div>
      <div class="modal-fact">
        <span class="k">Found</span>
        <span class="v">{sessionInfo.done_files} / {sessionInfo.total_files}</span>
      </div>
      <div class="modal-fact">
        <span class="k">Failed</span>
        <span class="v">{sessionInfo.failed_files || 0}</span>
      </div>
      <div class="modal-track">
        <span style="width: {sessionInfo.total_files > 0 ? Math.round(sessionInfo.done_files/sessionInfo.total_files*100) : 0}%"></span>
      </div>
    </div>

    {#if sessionInfo.status === 'completed'}
      <!-- Completed session: a new scan or cancel -->
      <div class="modal-actions is-grid">
        <button class="btn btn-quiet" type="button" on:click={() => showSessionModal = false} disabled={isScraping}>
          <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>
          Cancel
        </button>
        <button class="btn btn-primary" type="button" on:click={() => launchScraping(true)} disabled={isScraping}>
          <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="1 4 1 10 7 10"/><path d="M3.51 15a9 9 0 1 0 .49-3.48"/></svg>
          {isScraping ? 'Starting…' : 'New scan'}
        </button>
      </div>
    {:else}
      <!-- Incomplete session: cancel, restart or resume -->
      <div class="modal-actions is-grid-3">
        <button class="btn btn-quiet" type="button" on:click={() => showSessionModal = false} disabled={isScraping}>
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>
          Cancel
        </button>
        <button class="btn btn-err" type="button" on:click={() => launchScraping(true)} disabled={isScraping}>
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="1 4 1 10 7 10"/><path d="M3.51 15a9 9 0 1 0 .49-3.48"/></svg>
          Restart
        </button>
        <button class="btn btn-primary" type="button" on:click={() => launchScraping(false)} disabled={isScraping}>
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polygon points="5 3 19 12 5 21 5 3"/></svg>
          {isScraping ? '…' : 'Resume'}
        </button>
      </div>
    {/if}
  </div>
</div>
{/if}

{#if showRenameErrorsModal}
<div class="modal-backdrop" role="dialog" aria-modal="true" aria-labelledby="rename-errors-title" tabindex="-1"
     on:click|self={() => showRenameErrorsModal = false} on:keydown|self={(e) => e.key === 'Escape' && (showRenameErrorsModal = false)}>
  <div class="modal-box is-wide">
    <div class="modal-head">
      <svg class="modal-ico err" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="10"/><line x1="12" y1="8" x2="12" y2="12"/><line x1="12" y1="16" x2="12.01" y2="16"/></svg>
      <h2 id="rename-errors-title">Renaming errors</h2>
    </div>

    <p class="modal-text">The following problems were found while processing the files:</p>

    <div class="modal-errors">
      {#each renameErrors as err}
        <div class="modal-error">
          <div class="file">{err.file_id > 0 ? err.filename : 'System error'}</div>
          <div class="reason">{err.reason}</div>
        </div>
      {/each}
    </div>

    <div class="modal-actions">
      <button class="btn btn-primary" type="button" on:click={() => showRenameErrorsModal = false}>
        Close
      </button>
    </div>
  </div>
</div>
{/if}

<style>
  :global(body) {
    user-select: none;
    -webkit-user-select: none;
  }

  /* The log stream, the file names and the inspector are text: they have to
     be copyable. */
  :global(.logstream),
  :global(.results td),
  :global(.drawer-preview),
  :global(.inspector) {
    user-select: text;
    -webkit-user-select: text;
  }
</style>

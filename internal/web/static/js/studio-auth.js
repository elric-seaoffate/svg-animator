(function () {
  if (typeof window === 'undefined' || typeof document === 'undefined' || typeof window.fetch !== 'function') {
    return;
  }

  let csrfToken = '';
  let sessionState = {
    authenticated: true,
    authMethod: 'unknown',
    username: '',
    role: '',
    loginRequired: false,
    browserAuthConfigured: false,
    proxyAuthEnabled: false,
    logoutSupported: false,
    accessPolicyMode: ''
  };
  let checkingSession = false;

  function isSameOriginApiRequest(input) {
    try {
      const rawUrl = typeof input === 'string'
        ? input
        : (input && typeof input.url === 'string' ? input.url : '');
      if (!rawUrl) return false;
      const parsed = new URL(rawUrl, window.location.origin);
      return parsed.origin === window.location.origin && parsed.pathname.startsWith('/api/');
    } catch (_err) {
      return false;
    }
  }

  const nativeFetch = window.__svaNativeFetch || window.fetch.bind(window);
  window.__svaNativeFetch = nativeFetch;
  if (!window.__svaAuthFetchWrapped) {
    window.__svaAuthFetchWrapped = true;
    window.fetch = async function (input, init) {
      if (!isSameOriginApiRequest(input)) {
        return nativeFetch(input, init);
      }

      const opts = Object.assign({}, init || {});
      if (!opts.credentials) {
        opts.credentials = 'same-origin';
      }
      const method = String(opts.method || (input && input.method) || 'GET').toUpperCase();
      const isMutating = method === 'POST' || method === 'PUT' || method === 'PATCH' || method === 'DELETE';

      if (isMutating && csrfToken) {
        const headers = new Headers(opts.headers || (input && input.headers) || undefined);
        if (!headers.has('X-CSRF-Token')) {
          headers.set('X-CSRF-Token', csrfToken);
        }
        opts.headers = headers;
      }

      const resp = await nativeFetch(input, opts);

      // If an active proxied session expires or gets rejected with auth failure, re-check session state.
      const urlStr = typeof input === 'string' ? input : (input && input.url ? input.url : '');
      if ((resp.status === 401 || resp.status === 403) && !urlStr.includes('/api/auth/')) {
        if (sessionState.loginRequired || sessionState.authMethod === 'session') {
          void checkSession(false);
        }
      }
      return resp;
    };
  }

  function el(id) {
    return document.getElementById(id);
  }

  function updateHeaderUI() {
    const badge = el('studioUserBadge');
    const logoutBtn = el('btnStudioLogout');
    const showIdentity = sessionState.authenticated &&
      sessionState.username &&
      sessionState.authMethod !== 'lan' &&
      sessionState.authMethod !== 'loopback' &&
      sessionState.authMethod !== 'public';

    if (badge) {
      if (showIdentity) {
        badge.textContent = sessionState.username + (sessionState.role ? ' (' + sessionState.role + ')' : '');
        badge.style.display = 'inline-flex';
      } else {
        badge.textContent = '';
        badge.style.display = 'none';
      }
    }
    if (logoutBtn) {
      logoutBtn.style.display = (showIdentity && sessionState.logoutSupported) ? 'inline-flex' : 'none';
    }
  }

  function showAuthModal(errorMsg) {
    const modal = el('studioAuthModal');
    if (!modal) return;
    const notice = el('studioAuthConfigNotice');
    const form = el('studioAuthForm');
    const errBox = el('studioAuthError');
    if (errBox) {
      errBox.textContent = errorMsg || '';
      errBox.style.display = errorMsg ? 'block' : 'none';
    }
    if (notice && form) {
      if (!sessionState.browserAuthConfigured) {
        notice.style.display = 'block';
        form.style.display = sessionState.proxyAuthEnabled ? 'none' : 'flex';
      } else {
        notice.style.display = 'none';
        form.style.display = 'flex';
      }
    }
    modal.style.display = 'flex';
    const userInput = el('studioAuthUsername');
    if (userInput && form && form.style.display !== 'none') {
      setTimeout(() => userInput.focus(), 30);
    }
  }

  function hideAuthModal() {
    const modal = el('studioAuthModal');
    if (modal) modal.style.display = 'none';
    const pw = el('studioAuthPassword');
    if (pw) pw.value = '';
    const errBox = el('studioAuthError');
    if (errBox) {
      errBox.textContent = '';
      errBox.style.display = 'none';
    }
  }

  async function checkSession(refreshAfterAuth) {
    if (checkingSession) return sessionState;
    checkingSession = true;
    try {
      const resp = await nativeFetch('/api/auth/session', { cache: 'no-store', credentials: 'same-origin' });
      if (!resp.ok) return sessionState;
      const data = await resp.json();
      sessionState = Object.assign({}, sessionState, data);
      csrfToken = typeof data.csrfToken === 'string' ? data.csrfToken : '';
      updateHeaderUI();

      if (data.loginRequired) {
        showAuthModal('');
      } else {
        hideAuthModal();
        if (refreshAfterAuth && window.ProjectManager && typeof window.ProjectManager.refreshProjectsList === 'function') {
          try {
            window.ProjectManager.refreshProjectsList();
          } catch (_e) {}
        }
      }
    } catch (_err) {
      // Preserve existing offline/desktop behavior on network error.
    } finally {
      checkingSession = false;
    }
    return sessionState;
  }

  async function submitLogin(ev) {
    if (ev) ev.preventDefault();
    const userEl = el('studioAuthUsername');
    const passEl = el('studioAuthPassword');
    const errBox = el('studioAuthError');
    const btn = el('btnStudioLoginSubmit');
    const username = userEl ? String(userEl.value || '').trim() : '';
    const password = passEl ? String(passEl.value || '') : '';

    if (!username || !password) {
      if (errBox) {
        errBox.textContent = 'Enter both username and password.';
        errBox.style.display = 'block';
      }
      return;
    }

    if (btn) btn.disabled = true;
    try {
      const resp = await nativeFetch('/api/auth/login', {
        method: 'POST',
        credentials: 'same-origin',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ username: username, password: password })
      });
      const data = await resp.json().catch(() => ({}));
      if (!resp.ok || !data.authenticated) {
        const msg = (data && data.message) ? data.message : ('Sign-in failed (HTTP ' + resp.status + ')');
        if (errBox) {
          errBox.textContent = msg;
          errBox.style.display = 'block';
        }
        return;
      }
      csrfToken = typeof data.csrfToken === 'string' ? data.csrfToken : '';
      sessionState.authenticated = true;
      sessionState.authMethod = data.authMethod || 'session';
      sessionState.username = data.username || username;
      sessionState.role = data.role || 'editor';
      sessionState.loginRequired = false;
      sessionState.logoutSupported = true;
      updateHeaderUI();
      hideAuthModal();
      if (window.ProjectManager && typeof window.ProjectManager.refreshProjectsList === 'function') {
        try {
          window.ProjectManager.refreshProjectsList();
        } catch (_e) {}
      }
      if (window.StudioNotification && typeof window.StudioNotification.show === 'function') {
        window.StudioNotification.show('Signed in as ' + sessionState.username, 'success');
      }
    } catch (err) {
      if (errBox) {
        errBox.textContent = 'Network error during sign-in: ' + (err && err.message ? err.message : String(err));
        errBox.style.display = 'block';
      }
    } finally {
      if (btn) btn.disabled = false;
    }
  }

  async function submitLogout() {
    try {
      const headers = {};
      if (csrfToken) headers['X-CSRF-Token'] = csrfToken;
      await nativeFetch('/api/auth/logout', {
        method: 'POST',
        credentials: 'same-origin',
        headers: headers
      });
    } catch (_err) {
      // Clear local session state regardless
    }
    csrfToken = '';
    sessionState.authenticated = false;
    sessionState.authMethod = 'none';
    sessionState.username = '';
    sessionState.role = '';
    sessionState.logoutSupported = false;
    updateHeaderUI();
    await checkSession(false);
  }

  function init() {
    const form = el('studioAuthForm');
    if (form) form.addEventListener('submit', submitLogin);
    const logoutBtn = el('btnStudioLogout');
    if (logoutBtn) logoutBtn.addEventListener('click', submitLogout);
    void checkSession(false);
  }

  window.StudioAuth = {
    checkSession: function () { return checkSession(false); },
    logout: submitLogout,
    getState: function () {
      return {
        authenticated: sessionState.authenticated,
        authMethod: sessionState.authMethod,
        username: sessionState.username,
        role: sessionState.role,
        loginRequired: sessionState.loginRequired,
        accessPolicyMode: sessionState.accessPolicyMode
      };
    }
  };

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init);
  } else {
    init();
  }
})();

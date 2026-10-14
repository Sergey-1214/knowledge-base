import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { createRoot } from 'react-dom/client';
import './style.css';

const API = (import.meta.env.VITE_API_BASE_URL || '/api').replace(/\/$/, '');
const TOKEN_KEY = 'knowledge-hub-session';
const THEME_KEY = 'knowledge-hub-theme';
const PAGE_SIZE = 20;

function readSession() {
  try {
    return JSON.parse(localStorage.getItem(TOKEN_KEY) || sessionStorage.getItem(TOKEN_KEY) || 'null');
  } catch { return null; }
}

function saveSession(tokens, remember) {
  const value = JSON.stringify(tokens);
  localStorage.removeItem(TOKEN_KEY);
  sessionStorage.removeItem(TOKEN_KEY);
  (remember ? localStorage : sessionStorage).setItem(TOKEN_KEY, value);
}

function clearSession() {
  localStorage.removeItem(TOKEN_KEY);
  sessionStorage.removeItem(TOKEN_KEY);
}

let refreshPromise;
async function request(path, options = {}, retry = true) {
  const session = readSession();
  const headers = new Headers(options.headers || {});
  if (session?.access_token) headers.set('Authorization', `Bearer ${session.access_token}`);
  if (options.body && !(options.body instanceof FormData)) headers.set('Content-Type', 'application/json');
  let response = await fetch(`${API}${path}`, { ...options, headers });

  if (response.status === 401 && retry && session?.refresh_token && !['/login', '/register', '/refresh'].includes(path)) {
    refreshPromise ||= fetch(`${API}/refresh`, {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ refresh_token: session.refresh_token }),
    }).then(async (result) => {
      if (!result.ok) throw new Error('Сессия завершена. Войдите снова.');
      const tokens = await result.json();
      saveSession(tokens, Boolean(localStorage.getItem(TOKEN_KEY)));
      return tokens;
    }).finally(() => { refreshPromise = null; });
    try {
      const tokens = await refreshPromise;
      headers.set('Authorization', `Bearer ${tokens.access_token}`);
      response = await fetch(`${API}${path}`, { ...options, headers });
    } catch (error) {
      clearSession();
      window.dispatchEvent(new Event('session-expired'));
      throw error;
    }
  }
  if (!response.ok) {
    let message = `Запрос завершился ошибкой (${response.status})`;
    try {
      const type = response.headers.get('content-type') || '';
      message = type.includes('json') ? (await response.json()).error || message : (await response.text()) || message;
    } catch { /* use the status message */ }
    const error = new Error(message);
    error.status = response.status;
    throw error;
  }
  return response;
}

function formatSize(bytes) {
  if (bytes < 1024 * 1024) return `${Math.max(1, Math.round(bytes / 1024))} КБ`;
  return `${(bytes / (1024 * 1024)).toFixed(1).replace('.', ',')} МБ`;
}
function extension(filename) { return filename.split('.').pop().toLowerCase(); }
function formatDate(date) { return new Intl.DateTimeFormat('ru-RU', { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(date)); }
function statusText(status) { return ({ ready: 'Готово', uploading: 'Обрабатывается', failed: 'Ошибка' })[status] || status; }
function BrandMark() { return <span className="brand-mark">▰</span>; }

function Auth({ onAuthenticated }) {
  const [mode, setMode] = useState(location.hash === '#register' ? 'register' : 'login');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  useEffect(() => {
    const sync = () => setMode(location.hash === '#register' ? 'register' : 'login');
    addEventListener('hashchange', sync); return () => removeEventListener('hashchange', sync);
  }, []);
  async function submit(event) {
    event.preventDefault(); setError(''); setBusy(true);
    const form = new FormData(event.currentTarget);
    const email = String(form.get('email')).trim();
    const password = String(form.get('password'));
    const remember = Boolean(form.get('remember'));
    try {
      if (mode === 'register') {
        if (password !== form.get('confirm')) throw new Error('Пароли не совпадают.');
        await request('/register', { method: 'POST', body: JSON.stringify({ email, password }) }, false);
      }
      const response = await request('/login', { method: 'POST', body: JSON.stringify({ email, password }) }, false);
      const tokens = await response.json(); saveSession(tokens, remember); onAuthenticated(email);
    } catch (err) { setError(err.message); }
    finally { setBusy(false); }
  }
  return <main className="auth-screen">
    <section className="auth-brand"><BrandMark /><h1>Knowledge Hub</h1><p>Ваш умный помощник<br />по важным документам</p></section>
    <form className="auth-card" onSubmit={submit}>
      <h2>{mode === 'login' ? 'Вход в аккаунт' : 'Создание аккаунта'}</h2>
      <p>{mode === 'login' ? 'Продолжите работу с вашими документами' : 'Зарегистрируйтесь, чтобы начать работать'}</p>
      <label>Email<input name="email" type="email" placeholder="example@mail.com" autoComplete="email" required /></label>
      <label>Пароль<input name="password" type="password" placeholder={mode === 'register' ? 'Минимум 8 символов' : '••••••••'} autoComplete={mode === 'register' ? 'new-password' : 'current-password'} minLength={mode === 'register' ? 8 : 1} required /></label>
      {mode === 'register' ? <label>Подтвердите пароль<input name="confirm" type="password" placeholder="••••••••" autoComplete="new-password" minLength="8" required /></label> : <div className="form-line"><label className="check"><input name="remember" type="checkbox" /> Запомнить меня</label><span className="muted">Сброс пароля недоступен</span></div>}
      {error && <p className="error-message" role="alert">{error}</p>}
      <button className="primary" disabled={busy}>{busy ? 'Подождите…' : mode === 'login' ? 'Войти' : 'Зарегистрироваться'}</button>
      <p className="auth-switch">{mode === 'login' ? <>Нет аккаунта? <a href="#register">Зарегистрироваться</a></> : <>Уже есть аккаунт? <a href="#login">Войти</a></>}</p>
    </form>
  </main>;
}

function App() {
  const [session, setSession] = useState(readSession);
  const [email, setEmail] = useState('');
  const [documents, setDocuments] = useState([]);
  const [pagination, setPagination] = useState({ page: 1, total: 0, total_pages: 0 });
  const [page, setPage] = useState(1);
  const [filter, setFilter] = useState('all');
  const [search, setSearch] = useState('');
  const [selected, setSelected] = useState(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [uploadOpen, setUploadOpen] = useState(false);
  const [file, setFile] = useState(null);
  const [theme, setTheme] = useState(localStorage.getItem(THEME_KEY) || 'dark');
  const [mobileMenu, setMobileMenu] = useState(false);
  const [currentPage, setCurrentPage] = useState('documents');
  const [chats, setChats] = useState([]);
  const [chatMessages, setChatMessages] = useState([]);
  const [activeChatId, setActiveChatId] = useState('');
  const [chatSearch, setChatSearch] = useState('');
  const [historySearch, setHistorySearch] = useState('');
  const [chatDraft, setChatDraft] = useState('');
  const [chatLoading, setChatLoading] = useState(false);
  const [chatBusy, setChatBusy] = useState(false);
  const [chatError, setChatError] = useState('');

  useEffect(() => { document.body.classList.toggle('light', theme === 'light'); }, [theme]);
  useEffect(() => {
    const expired = () => { setSession(null); setError('Сессия завершена. Войдите снова.'); };
    addEventListener('session-expired', expired); return () => removeEventListener('session-expired', expired);
  }, []);
  const loadDocuments = useCallback(async (targetPage = 1) => {
    if (!readSession()) return;
    setLoading(true); setError('');
    try {
      const response = await request(`/documents?page=${targetPage}&page_size=${PAGE_SIZE}`);
      const data = await response.json();
      setDocuments(data.items || []); setPagination(data.pagination); setPage(targetPage);
    } catch (err) { setError(err.message); }
    finally { setLoading(false); }
  }, []);
  useEffect(() => { if (session) loadDocuments(1); }, [session, loadDocuments]);
  const loadChats = useCallback(async () => {
    if (!readSession()) return;
    setChatLoading(true); setChatError('');
    try {
      const response = await request('/chats');
      setChats(await response.json());
    } catch (err) {
      setChatError(err.status === 404
        ? 'Маршруты чатов ещё не реализованы в gateway. Контракт готов в api_gateway/api/openapi.yaml.'
        : err.message);
    } finally { setChatLoading(false); }
  }, []);
  const loadChatMessages = useCallback(async (chatId) => {
    setChatError('');
    try {
      const response = await request(`/chats/${encodeURIComponent(chatId)}/messages`);
      setChatMessages(await response.json());
    } catch (err) {
      setChatMessages([]);
      setChatError(err.status === 404
        ? 'Маршрут сообщений чата ещё не реализован. Смотрите контракт в api_gateway/api/openapi.yaml.'
        : err.message);
    }
  }, []);
  useEffect(() => {
    if (session && (currentPage === 'chat' || currentPage === 'history')) loadChats();
  }, [session, currentPage, loadChats]);

  async function logout() {
    const current = readSession();
    try { if (current?.refresh_token) await request('/logout', { method: 'POST', body: JSON.stringify({ refresh_token: current.refresh_token }) }, false); }
    catch (err) { setError(err.message); }
    finally { clearSession(); setSession(null); setDocuments([]); setSelected(null); }
  }
  function changeTheme() { const next = theme === 'light' ? 'dark' : 'light'; setTheme(next); localStorage.setItem(THEME_KEY, next); }
  async function upload(event) {
    event.preventDefault();
    const form = event.currentTarget;
    if (!file) { setError('Сначала выберите файл.'); return; }
    setBusy(true); setError('');
    try {
      const body = new FormData(); body.append('file', file);
      await request('/documents', { method: 'POST', body });
      setUploadOpen(false); setFile(null); form.reset(); await loadDocuments(1);
    } catch (err) { setError(err.message); }
    finally { setBusy(false); }
  }
  async function download(document) {
    try {
      const response = await request(`/documents/${encodeURIComponent(document.id)}`);
      const blob = await response.blob(); const url = URL.createObjectURL(blob);
      const anchor = window.document.createElement('a'); anchor.href = url; anchor.download = document.filename;
      window.document.body.appendChild(anchor); anchor.click(); anchor.remove(); URL.revokeObjectURL(url);
    } catch (err) { setError(err.message); }
  }
  async function createChat() {
    setChatError(''); setChatBusy(true);
    try {
      const response = await request('/chats', { method: 'POST' });
      const chat = await response.json();
      setActiveChatId(chat.id); setChatMessages([]); setCurrentPage('chat');
      await loadChats(); await loadChatMessages(chat.id);
    } catch (err) {
      setChatError(err.status === 404
        ? 'Маршрут создания чата ещё не реализован. Контракт готов в api_gateway/api/openapi.yaml.'
        : err.message);
    } finally { setChatBusy(false); }
  }
  async function sendChatMessage(event) {
    event.preventDefault();
    const content = chatDraft.trim();
    if (!content || !activeChatId || chatBusy) return;
    setChatBusy(true); setChatError('');
    try {
      const response = await request(`/chats/${encodeURIComponent(activeChatId)}/messages`, {
        method: 'POST', body: JSON.stringify({ content }),
      });
      const turn = await response.json();
      setChatMessages((current) => [...current, turn.user_message, turn.assistant_message]);
      setChatDraft(''); await loadChats();
    } catch (err) {
      setChatError(err.status === 404
        ? 'Маршрут AI-ответа ещё не реализован. Реализуйте POST /chats/{chat_id}/messages по контракту OpenAPI.'
        : err.message);
    } finally { setChatBusy(false); }
  }

  const visibleDocuments = useMemo(() => documents.filter((item) => (filter === 'all' || extension(item.filename) === filter) && item.filename.toLowerCase().includes(search.toLowerCase())), [documents, filter, search]);
  if (!session) return <Auth onAuthenticated={(userEmail) => { setEmail(userEmail); setSession(readSession()); }} />;

  return <div className="app">
    <aside className={mobileMenu ? 'sidebar-open' : ''}>
      <a className="logo" href="#documents"><BrandMark />Knowledge Hub</a>
      <nav><a className={currentPage === 'documents' ? 'active' : ''} href="#documents" onClick={(event) => { event.preventDefault(); setCurrentPage('documents'); setMobileMenu(false); }}>▣ <span>Документы</span></a><a className={currentPage === 'chat' ? 'active' : ''} href="#chat" onClick={(event) => { event.preventDefault(); setCurrentPage('chat'); setMobileMenu(false); }}>◉ <span>Чат с AI</span></a><a className={currentPage === 'history' ? 'active' : ''} href="#history" onClick={(event) => { event.preventDefault(); setCurrentPage('history'); setMobileMenu(false); }}>◷ <span>История чатов</span></a><a className={currentPage === 'settings' ? 'active' : ''} href="#settings" onClick={(event) => { event.preventDefault(); setCurrentPage('settings'); setMobileMenu(false); }}>⚙ <span>Настройки</span></a></nav>
      <button className="logout" onClick={logout}>↪ <span>Выйти</span></button>
    </aside>
    <section className="workspace">
      <header><button className="mobile-menu" onClick={() => setMobileMenu(!mobileMenu)}>☰</button><div></div><button className="round" title="Сменить тему" onClick={changeTheme}>{theme === 'light' ? '☀' : '☾'}</button><span className="avatar">{(email || 'А').slice(0, 1).toUpperCase()}</span></header>
      {currentPage === 'documents' ? <main className="page">
        <div className="title-row"><div><h1>Документы</h1><p>Управляйте файлами и находите нужное за секунды</p></div><button className="primary" onClick={() => { setError(''); setUploadOpen(true); }}>＋ Загрузить документ</button></div>
        <input className="search" aria-label="Поиск документов" placeholder="⌕  Поиск документов..." value={search} onChange={(event) => setSearch(event.target.value)} />
        <div className="filters">{[['all', 'Все'], ['pdf', 'PDF'], ['docx', 'DOCX'], ['txt', 'TXT']].map(([key, label]) => <button key={key} className={`chip ${filter === key ? 'active' : ''}`} onClick={() => setFilter(key)}>{label}</button>)}<span className="sort">Новые сначала</span></div>
        {error && <div className="error-banner" role="alert"><span>{error}</span><button onClick={() => setError('')} aria-label="Закрыть">×</button></div>}
        {loading ? <p className="empty">Загружаем документы…</p> : <div className="document-list">{visibleDocuments.length ? visibleDocuments.map((item) => <button className="document document-button" key={item.id} onClick={() => setSelected(item)}>
          <span className={`doc-icon ${extension(item.filename)}`}>{extension(item.filename).toUpperCase()}</span><span className="doc-info"><strong>{item.filename}</strong><span>{extension(item.filename).toUpperCase()} · {formatSize(item.size_bytes)} · {formatDate(item.created_at)}</span></span><span className={`status ${item.status === 'failed' ? 'error' : item.status === 'ready' ? '' : 'processing'}`}>{statusText(item.status)}</span><span className="more" aria-hidden="true">⋯</span>
        </button>) : <p className="empty">{documents.length ? 'Документы не найдены по выбранному фильтру' : 'Документов пока нет — загрузите первый файл.'}</p>}</div>}
        {pagination.total_pages > 1 && <div className="pagination"><button className="outline" disabled={page <= 1 || loading} onClick={() => loadDocuments(page - 1)}>← Назад</button><span>Страница {pagination.page} из {pagination.total_pages} · {pagination.total} документов</span><button className="outline" disabled={page >= pagination.total_pages || loading} onClick={() => loadDocuments(page + 1)}>Далее →</button></div>}
      </main> : currentPage === 'chat' ? <main className="page"><div className="chat-layout">
        <section className="chat-side"><div className="title-row"><h2>Чаты</h2><button className="small primary" disabled={chatBusy} onClick={createChat}>＋ Новый чат</button></div><input className="search" placeholder="⌕  Поиск чатов..." value={chatSearch} onChange={(event) => setChatSearch(event.target.value)} /><div id="chat-list">{chats.filter((chat) => chat.title.toLowerCase().includes(chatSearch.toLowerCase())).map((chat) => <button key={chat.id} className={`chat-row ${chat.id === activeChatId ? 'active' : ''}`} onClick={() => { setActiveChatId(chat.id); setChatMessages([]); loadChatMessages(chat.id); }}><b>{chat.title}</b><small>{formatDate(chat.updated_at)}</small></button>)}{chatLoading && <p className="empty">Загружаем чаты…</p>}{!chatLoading && !chats.length && !chatError && <p className="empty">Чатов пока нет</p>}</div></section>
        <section className="conversation"><div className="title-row"><div><h1>{chats.find((chat) => chat.id === activeChatId)?.title || 'Чат с AI'}</h1><p>Ответы формируются по вашим документам</p></div></div>
          {chatError && <div className="error-banner" role="alert"><span>{chatError}</span><button onClick={() => setChatError('')} aria-label="Закрыть">×</button></div>}
          <div id="messages" className="messages">{!activeChatId && <p className="empty">Создайте новый чат, чтобы задать вопрос по документам.</p>}{activeChatId && !chatMessages.length && !chatError && <p className="empty">Напишите вопрос по загруженным документам.</p>}{chatMessages.map((message) => <div className={`message ${message.role === 'user' ? 'user' : 'ai'}`} key={message.id}><strong>{message.role === 'assistant' ? 'Knowledge Hub AI' : 'Вы'}</strong>{message.content}</div>)}</div>
          <form className="message-form" onSubmit={sendChatMessage}><input placeholder={activeChatId ? 'Напишите сообщение...' : 'Сначала создайте новый чат'} value={chatDraft} onChange={(event) => setChatDraft(event.target.value)} disabled={!activeChatId || chatBusy} required /><button className="primary" aria-label="Отправить" disabled={!activeChatId || chatBusy || !chatDraft.trim()}>{chatBusy ? '…' : '➤'}</button></form>
        </section>
      </div></main> : currentPage === 'history' ? <main className="page"><div className="title-row"><div><h1>История чатов</h1><p>Вернитесь к сохранённым обсуждениям</p></div><button className="primary" disabled={chatBusy} onClick={createChat}>＋ Новый чат</button></div><input className="search" placeholder="⌕  Поиск чатов..." value={historySearch} onChange={(event) => setHistorySearch(event.target.value)} />{chatError && <div className="error-banner" role="alert"><span>{chatError}</span><button onClick={() => setChatError('')} aria-label="Закрыть">×</button></div>}<div className="history-list">{chats.filter((chat) => chat.title.toLowerCase().includes(historySearch.toLowerCase())).map((chat) => <button className="history-item history-button" key={chat.id} onClick={() => { setActiveChatId(chat.id); setCurrentPage('chat'); loadChatMessages(chat.id); }}>◷<div><b>{chat.title}</b><span>Последнее сообщение: {formatDate(chat.updated_at)}</span></div><small>Открыть чат</small></button>)}{chatLoading && <p className="empty">Загружаем историю…</p>}{!chatLoading && !chats.length && !chatError && <p className="empty">История чатов пуста</p>}</div></main> : <section className="page settings-page" id="settings"><h1>Настройки</h1><div className="settings-card"><h3>Оформление</h3><p>Выберите комфортную тему интерфейса.</p><button className="outline" onClick={changeTheme}>Сменить тему</button></div><div className="settings-card"><h3>Аккаунт</h3><p>{email}</p><button className="outline" onClick={logout}>Выйти из аккаунта</button></div></section>}
    </section>

    {selected && <div className="modal" onMouseDown={(event) => { if (event.target === event.currentTarget) setSelected(null); }}><section className="modal-card detail-card"><button className="close" onClick={() => setSelected(null)} aria-label="Закрыть">×</button><h2>{selected.filename}</h2><p className="muted">Загружен {formatDate(selected.created_at)}</p><div className="detail-preview"><span className={`doc-icon ${extension(selected.filename)}`}>{extension(selected.filename).toUpperCase()}</span></div><div className="meta"><div><small>Тип файла</small>{selected.content_type}</div><div><small>Размер</small>{formatSize(selected.size_bytes)}</div><div><small>Статус</small>{statusText(selected.status)}</div><div><small>Дата загрузки</small>{formatDate(selected.created_at)}</div></div><div className="modal-actions"><button className="primary" onClick={() => download(selected)}>⇩ Скачать файл</button></div></section></div>}
    {uploadOpen && <div className="modal" onMouseDown={(event) => { if (event.target === event.currentTarget && !busy) setUploadOpen(false); }}><form className="modal-card" onSubmit={upload}><button type="button" className="close" onClick={() => setUploadOpen(false)} aria-label="Закрыть">×</button><h2>Загрузить документ</h2><label className="drop-zone" onDragOver={(event) => event.preventDefault()} onDrop={(event) => { event.preventDefault(); const dropped = event.dataTransfer.files[0]; if (dropped) setFile(dropped); }}>⇧<strong>Перетащите файл сюда</strong><span>или выберите на компьютере</span><small>Поддерживаются PDF, DOCX, TXT<br />Максимальный размер: 20 МиБ</small><input type="file" accept=".pdf,.docx,.txt" hidden onChange={(event) => setFile(event.target.files[0] || null)} /></label>{file && <div className="selected-file">◉ {file.name} · {formatSize(file.size)}</div>}{error && <p className="error-message" role="alert">{error}</p>}<div className="modal-actions"><button type="button" className="outline close" disabled={busy} onClick={() => setUploadOpen(false)}>Отмена</button><button className="primary" disabled={busy || !file}>{busy ? 'Загружаем…' : 'Загрузить'}</button></div></form></div>}
  </div>;
}

createRoot(document.getElementById('root')).render(<App />);

import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { createRoot } from 'react-dom/client';
import logoSvg from '../imgs/unit.svg?raw';
import './style.css';

const API = (import.meta.env.VITE_API_BASE_URL || '/api').replace(/\/$/, '');
const TOKEN_KEY = 'knowledge-hub-session';
const THEME_KEY = 'knowledge-hub-theme';
const PALETTE_KEY = 'knowledge-hub-palette';
const PAGE_SIZE = 20;
const SUBSCRIPTION_PLAN_IDS = [1, 2, 3];
const PALETTES = [
  { id: 'classic', name: 'Классическая', colors: ['#11100e', '#d4ae55', '#f0cf75'] },
  { id: 'neon', name: 'Неоновая мята', colors: ['#171717', '#00F5D4', '#FF2475'] },
  { id: 'paper', name: 'Бумажный', colors: ['#F5F0DC', '#F0442E', '#171717'] },
  { id: 'vintage', name: 'Винтажный', colors: ['#F2C14E', '#28666E', '#F4EDE0'] },
  { id: 'nature', name: 'Природный', colors: ['#B8C98A', '#365447', '#7650A8'] },
  { id: 'wine', name: 'Винный', colors: ['#773344', '#C2A878', '#191716'] },
];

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
function subscriptionStatusText(status) { return ({ active: 'Активна', cancelled: 'Отменена', expired: 'Истекла' })[status] || status; }
function subscriptionMetricLabel(name) {
  return ({ files_count: 'Документы', max_file_size_bytes: 'Размер файла', ai_requests: 'Запросы к AI', ai_tokens: 'Токены AI', storage_bytes: 'Хранилище' })[name] || name;
}
function subscriptionMetricValue(name, value) {
  return name.endsWith('_bytes') ? formatSize(value) : Number(value || 0).toLocaleString('ru-RU');
}
function readAccessClaims(token) {
  try {
    const encoded = token?.split('.')[1];
    if (!encoded) return {};
    const normalized = encoded.replace(/-/g, '+').replace(/_/g, '/');
    const bytes = Uint8Array.from(atob(normalized.padEnd(Math.ceil(normalized.length / 4) * 4, '=')), (char) => char.charCodeAt(0));
    return JSON.parse(new TextDecoder().decode(bytes));
  } catch { return {}; }
}
function BrandMark() { return <span className="brand-mark" aria-hidden="true" dangerouslySetInnerHTML={{ __html: logoSvg }} />; }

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

function SubscriptionPage({ isAdmin, userId }) {
  const [subscription, setSubscription] = useState(null);
  const [plans, setPlans] = useState([]);
  const [loading, setLoading] = useState(true);
  const [busyPlanId, setBusyPlanId] = useState(null);
  const [cancelling, setCancelling] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [myRequests, setMyRequests] = useState([]);
  const [assignEmail, setAssignEmail] = useState('');
  const [expiresAt, setExpiresAt] = useState(() => {
    const date = new Date(Date.now() + 30 * 24 * 60 * 60 * 1000);
    return new Date(date.getTime() - date.getTimezoneOffset() * 60000).toISOString().slice(0, 16);
  });

  const loadSubscription = useCallback(async () => {
    setLoading(true);
    setError('');
    const [subscriptionResult, usageResult, plansResult] = await Promise.all([
      request('/subscriptions/me').then((response) => response.json()).then((data) => ({ data })).catch((err) => ({ error: err })),
      request('/subscriptions/me/usage').then((response) => response.json()).then((data) => ({ data })).catch((err) => ({ error: err })),
      Promise.all(SUBSCRIPTION_PLAN_IDS.map((id) => request(`/plans/${id}`).then((response) => response.json())))
        .then((data) => ({ data })).catch((err) => ({ error: err })),
    ]);

    if (subscriptionResult.data) setSubscription(subscriptionResult.data);
    else setError(subscriptionResult.error.message);
    if (plansResult.data) setPlans(plansResult.data);
    else setError((current) => current || plansResult.error.message);
    if (usageResult.error) setError((current) => current || usageResult.error.message);
    else if (subscriptionResult.data && usageResult.data) {
      setSubscription((current) => ({ ...current, metrics: usageResult.data.metrics || [] }));
    }
    setLoading(false);
  }, []);

  useEffect(() => { loadSubscription(); }, [loadSubscription]);

  useEffect(() => { if (!isAdmin) request('/subscriptions/me/requests').then((r) => r.json()).then(setMyRequests).catch(() => {}); }, [isAdmin]);

  async function changePlan(plan) {
    const targetUser = subscription?.user_id || userId;
    if (!isAdmin || !targetUser) return;
    setBusyPlanId(plan.id);
    setError('');
    setNotice('');
    try {
      if (subscription?.status === 'active') {
        await request(`/admin/subscriptions/${encodeURIComponent(targetUser)}/plan`, {
          method: 'PUT', body: JSON.stringify({ plan_id: plan.id }),
        });
      } else {
        if (!expiresAt) throw new Error('Укажите дату окончания подписки.');
        await request(`/admin/subscriptions/${encodeURIComponent(targetUser)}`, {
          method: 'POST', body: JSON.stringify({ plan_id: plan.id, expires_at: new Date(expiresAt).toISOString() }),
        });
      }
      setNotice(`Тариф «${plan.name}» назначен.`);
      await loadSubscription();
    } catch (err) { setError(err.message); }
    finally { setBusyPlanId(null); }
  }

  async function cancelSubscription() {
    const targetUser = subscription?.user_id || userId;
    if (!isAdmin || !targetUser) return;
    setCancelling(true);
    setError('');
    setNotice('');
    try {
      await request(`/admin/subscriptions/${encodeURIComponent(targetUser)}`, { method: 'DELETE' });
      setNotice('Подписка отменена.');
      await loadSubscription();
    } catch (err) { setError(err.message); }
    finally { setCancelling(false); }
  }

  async function requestPlan(plan) {
    setBusyPlanId(plan.id); setError(''); setNotice('');
    try { await request('/subscriptions/me/requests', { method: 'POST', body: JSON.stringify({ plan_id: plan.id, email }) }); setNotice(`Запрос на тариф «${plan.name}» отправлен администратору.`); setMyRequests(await request('/subscriptions/me/requests').then((r) => r.json())); }
    catch (err) { setError(err.message); } finally { setBusyPlanId(null); }
  }

  async function assignByEmail(plan) {
    if (!assignEmail.trim() || !expiresAt) { setError('Укажите email пользователя и срок подписки.'); return; }
    setBusyPlanId(plan.id); setError(''); setNotice('');
    try { await request('/admin/subscriptions/by-email', { method: 'POST', body: JSON.stringify({ email: assignEmail.trim(), plan_id: plan.id, expires_at: new Date(expiresAt).toISOString() }) }); setNotice(`Тариф «${plan.name}» назначен пользователю ${assignEmail.trim()}.`); setAssignEmail(''); }
    catch (err) { setError(err.message); } finally { setBusyPlanId(null); }
  }

  const usageByName = new Map((subscription?.metrics || []).map((metric) => [metric.name, metric]));
  return <main className="page subscription-page">
    <div className="title-row"><div><h1>Подписка</h1><p>Ваш тариф, лимиты и использование ресурсов</p></div><button className="outline" onClick={loadSubscription} disabled={loading}>Обновить данные</button></div>
    {error && <div className="error-banner" role="alert"><span>{error}</span><button onClick={() => setError('')} aria-label="Закрыть">×</button></div>}
    {notice && <div className="subscription-notice" role="status">{notice}</div>}
    {loading && <p className="empty">Загружаем данные подписки…</p>}
    {!loading && subscription && <section className="subscription-overview">
      <div><span className="eyebrow">Текущий тариф</span><h2>{subscription.plan_name}</h2></div>
      <span className={`subscription-status ${subscription.status}`}>{subscriptionStatusText(subscription.status)}</span>
      <div className="subscription-dates"><span>Оформлена: {formatDate(subscription.created_at)}</span><span>Действует до: {formatDate(subscription.expires_at)}</span></div>
      {isAdmin && subscription.status === 'active' && <button className="outline subscription-cancel" onClick={cancelSubscription} disabled={cancelling}>{cancelling ? 'Отменяем…' : 'Отменить подписку'}</button>}
    </section>}
    {!loading && subscription?.metrics?.length > 0 && <section className="subscription-usage">
      <h2>Использование лимитов</h2>
      <div className="usage-grid">{subscription.metrics.map((metric) => {
        const consumed = metric.used + metric.reserved;
        const percent = metric.kind === 'operation' || metric.limit <= 0 ? 0 : Math.min(100, Math.round((consumed / metric.limit) * 100));
        return <article className="usage-card" key={metric.name}>
          <div className="usage-card-heading"><strong>{subscriptionMetricLabel(metric.name)}</strong><span>{metric.kind === 'operation' ? 'на операцию' : `${subscriptionMetricValue(metric.name, metric.remaining)} осталось`}</span></div>
          <div className="usage-values"><b>{subscriptionMetricValue(metric.name, metric.kind === 'operation' ? metric.limit : consumed)}</b><span>из {subscriptionMetricValue(metric.name, metric.limit)}{metric.kind === 'operation' ? ' / запрос' : ''}</span></div>
          {metric.kind !== 'operation' && <div className="usage-meter"><span style={{ width: `${percent}%` }} /></div>}
          {metric.period_end && <small>Период до {formatDate(metric.period_end)}</small>}
        </article>;
      })}</div>
    </section>}
    <section className="subscription-plans">
      <div className="title-row"><div><h2>Тарифы</h2><p>Лимиты загружаются из сервиса подписок</p></div></div>
      {plans.length > 0 ? <div className="plan-grid">{plans.map((plan) => {
        const isCurrent = Number(subscription?.plan_id) === Number(plan.id) && subscription?.status === 'active';
        return <article className={`plan-card ${isCurrent ? 'current' : ''}`} key={plan.id}>
          <div className="plan-card-heading"><h3>{plan.name}</h3>{isCurrent && <span className="plan-current">Текущий</span>}</div>
          <ul>{plan.metrics.map((metric) => {
            const currentMetric = isCurrent ? usageByName.get(metric.name) : null;
            return <li key={metric.name}><span>{subscriptionMetricLabel(metric.name)}</span><strong>{subscriptionMetricValue(metric.name, metric.limit)}{metric.kind === 'operation' ? ' / запрос' : ''}</strong>{currentMetric && metric.kind !== 'operation' && <small>Использовано: {subscriptionMetricValue(metric.name, currentMetric.used + currentMetric.reserved)}</small>}</li>;
          })}</ul>
          {isAdmin && <button className={isCurrent ? 'outline' : 'primary'} onClick={() => changePlan(plan)} disabled={isCurrent || busyPlanId !== null || cancelling}>{busyPlanId === plan.id ? 'Сохраняем…' : isCurrent ? 'Текущий тариф' : subscription?.status === 'active' ? 'Назначить тариф себе' : 'Оформить себе'}</button>}
          {isAdmin && <button className="outline" onClick={() => assignByEmail(plan)} disabled={busyPlanId !== null}>Назначить по email</button>}
          {!isAdmin && <button className="primary" onClick={() => requestPlan(plan)} disabled={busyPlanId !== null || myRequests.some((item) => Number(item.plan_id) === Number(plan.id) && item.status === 'pending')}>{myRequests.some((item) => Number(item.plan_id) === Number(plan.id) && item.status === 'pending') ? 'Запрос отправлен' : busyPlanId === plan.id ? 'Отправляем…' : 'Запросить подписку'}</button>}
        </article>;
      })}</div> : !loading && <p className="empty">Не удалось загрузить список тарифов.</p>}
      {isAdmin && <div className="subscription-expiry"><label>Email пользователя<input type="email" value={assignEmail} onChange={(event) => setAssignEmail(event.target.value)} placeholder="user@example.com" /></label><label>Срок подписки<input type="datetime-local" value={expiresAt} min={new Date().toISOString().slice(0, 16)} onChange={(event) => setExpiresAt(event.target.value)} /></label><small>Заполните email и выберите тариф выше.</small></div>}
      {!isAdmin && <><p className="subscription-admin-note">Выберите тариф и отправьте запрос администратору.</p>{myRequests.length > 0 && <section className="subscription-usage"><h2>Мои запросы</h2><div className="history-list">{myRequests.map((item) => <article className="history-item" key={item.id}><b>{item.plan_name}</b><span>{formatDate(item.created_at)}</span><span>{item.status === 'pending' ? 'На рассмотрении' : item.status === 'approved' ? 'Одобрено' : 'Отклонено'}</span></article>)}</div></section>}</>}
    </section>
  </main>;
}

function AdminRequestsPage() {
  const [items, setItems] = useState([]); const [error, setError] = useState(''); const [busy, setBusy] = useState('');
  const load = useCallback(() => request('/admin/subscription-requests?status=pending').then((r) => r.json()).then(setItems).catch((e) => setError(e.message)), []);
  useEffect(() => { load(); }, [load]);
  async function resolve(item, status) { setBusy(item.id); setError(''); try { await request(`/admin/subscription-requests/${item.id}/resolve`, { method: 'POST', body: JSON.stringify({ status }) }); await load(); } catch (e) { setError(e.message); } finally { setBusy(''); } }
  return <main className="page"><div className="title-row"><div><h1>Запросы подписок</h1><p>Заявки пользователей на подключение тарифа</p></div><button className="outline" onClick={load}>Обновить</button></div>{error && <div className="error-banner" role="alert">{error}</div>}<div className="history-list">{items.map((item) => <article className="history-item history-entry" key={item.id}><div className="history-description"><b>{item.email}</b><span>{item.plan_name} · {formatDate(item.created_at)}</span></div><button className="primary" disabled={Boolean(busy)} onClick={() => resolve(item, 'approved')}>{busy === item.id ? 'Сохраняем…' : 'Одобрить на 30 дней'}</button><button className="outline" disabled={Boolean(busy)} onClick={() => resolve(item, 'rejected')}>Отклонить</button></article>)}{!items.length && !error && <p className="empty">Ожидающих запросов нет.</p>}</div></main>;
}

function App() {
  const [session, setSession] = useState(readSession);
  const accessClaims = useMemo(() => readAccessClaims(session?.access_token), [session]);
  const isAdmin = (accessClaims.role || accessClaims.Role) === 'admin';
  const tokenUserId = accessClaims.sub || accessClaims.UserID || accessClaims.user_id || '';
  const [email, setEmail] = useState(() => localStorage.getItem('knowledge-hub-email') || sessionStorage.getItem('knowledge-hub-email') || '');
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
  const [palette, setPalette] = useState(() => PALETTES.some((item) => item.id === localStorage.getItem(PALETTE_KEY)) ? localStorage.getItem(PALETTE_KEY) : 'classic');
  const [mobileMenu, setMobileMenu] = useState(false);
  const [currentPage, setCurrentPage] = useState('documents');
  const [chats, setChats] = useState([]);
  const [chatMessages, setChatMessages] = useState([]);
  const [activeChatId, setActiveChatId] = useState('');
  const [activeChat, setActiveChat] = useState(null);
  const [chatSearch, setChatSearch] = useState('');
  const [historySearch, setHistorySearch] = useState('');
  const [chatDraft, setChatDraft] = useState('');
  const [chatLoading, setChatLoading] = useState(false);
  const [chatBusy, setChatBusy] = useState(false);
  const [chatError, setChatError] = useState('');
  const [streamConnected, setStreamConnected] = useState(false);

  useEffect(() => { document.body.classList.toggle('light', theme === 'light'); }, [theme]);
  useEffect(() => { document.body.dataset.palette = palette; }, [palette]);
  useEffect(() => {
    const container = window.document.getElementById('messages');
    if (container) container.scrollTop = container.scrollHeight;
  }, [chatMessages, currentPage]);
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
      const response = await request('/chats?limit=100&offset=0');
      setChats(await response.json());
    } catch (err) {
      setChatError(err.message);
    } finally { setChatLoading(false); }
  }, []);
  const loadChatMessages = useCallback(async (chatId) => {
    try {
      const response = await request(`/chats/${encodeURIComponent(chatId)}/messages?limit=100&offset=0`);
      const messages = await response.json();
      setChatMessages(messages);
      return messages;
    } catch (err) {
      setChatMessages([]);
      setChatError(err.message);
      return [];
    }
  }, []);
  useEffect(() => {
    if (session && (currentPage === 'chat' || currentPage === 'history')) loadChats();
  }, [session, currentPage, loadChats]);
  useEffect(() => {
    if (!session || !activeChatId || currentPage !== 'chat') {
      setStreamConnected(false);
      return undefined;
    }
    const controller = new AbortController();
    const signal = controller.signal;
    setStreamConnected(false);
    const connect = async () => {
      try {
        const response = await request(`/chats/${encodeURIComponent(activeChatId)}/events`, {
          headers: { Accept: 'text/event-stream' }, signal,
        });
        if (!response.body) throw new Error('Сервер не поддерживает потоковые ответы.');
        setStreamConnected(true);
        const existingMessages = await loadChatMessages(activeChatId);
        await Promise.allSettled(existingMessages
          .filter((message) => message.role === 'assistant' && message.status === 'pending')
          .map((message) => refreshChatMessage(message.id, activeChatId, signal)));

        const reader = response.body.getReader();
        const decoder = new TextDecoder();
        let buffer = '';
        while (!signal.aborted) {
          const { value, done } = await reader.read();
          if (done) break;
          buffer += decoder.decode(value, { stream: true });
          let boundary;
          while ((boundary = /\r?\n\r?\n/.exec(buffer))) {
            const frame = buffer.slice(0, boundary.index);
            buffer = buffer.slice(boundary.index + boundary[0].length);
            const eventType = frame.split(/\r?\n/).find((line) => line.startsWith('event:'))?.slice(6).trim();
            const data = frame.split(/\r?\n/).filter((line) => line.startsWith('data:')).map((line) => line.slice(5).trim()).join('\n');
            if (['message.ready', 'message.failed'].includes(eventType) && data) {
              try {
                const messageId = JSON.parse(data).message_id;
                if (messageId) await refreshChatMessage(messageId, activeChatId, signal);
              } catch (err) {
                if (!signal.aborted) setChatError(err.message);
              }
            }
          }
        }
        if (!signal.aborted) setStreamConnected(false);
      } catch (err) {
        if (!signal.aborted) {
          setStreamConnected(false);
          setChatError(err.message);
        }
      }
    };
    connect();
    return () => controller.abort();
  }, [session, activeChatId, currentPage, loadChatMessages]);

  async function logout() {
    const current = readSession();
    try { if (current?.refresh_token) await request('/logout', { method: 'POST', body: JSON.stringify({ refresh_token: current.refresh_token }) }, false); }
    catch (err) { setError(err.message); }
    finally { clearSession(); localStorage.removeItem('knowledge-hub-email'); sessionStorage.removeItem('knowledge-hub-email'); setEmail(''); setSession(null); setDocuments([]); setSelected(null); }
  }
  function changeTheme() { const next = theme === 'light' ? 'dark' : 'light'; setTheme(next); localStorage.setItem(THEME_KEY, next); }
  function changePalette(next) { setPalette(next); localStorage.setItem(PALETTE_KEY, next); }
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
      const response = await request('/chats', { method: 'POST', body: JSON.stringify({ name: 'Новый чат' }) });
      const chat = await response.json();
      setActiveChat(chat); setActiveChatId(chat.id); setChatMessages([]); setCurrentPage('chat');
      await loadChats();
    } catch (err) {
      setChatError(err.message);
    } finally { setChatBusy(false); }
  }
  async function sendChatMessage(event) {
    event.preventDefault();
    const content = chatDraft.trim();
    if (!content || !activeChatId || chatBusy || !streamConnected) return;
    setChatBusy(true); setChatError('');
    try {
      const response = await request('/messages', {
        method: 'POST', body: JSON.stringify({ chat_id: activeChatId, text: content }),
      });
      const turn = await response.json();
      setChatMessages((current) => {
        const next = [...current];
        for (const message of [turn.user_message, turn.assistant_message]) {
          const index = next.findIndex((item) => item.id === message.id);
          if (index < 0) next.push(message); else next[index] = message;
        }
        return next;
      });
      setChatDraft(''); await loadChats();
    } catch (err) {
      setChatError(err.message);
    } finally { setChatBusy(false); }
  }
  async function refreshChatMessage(messageId, chatId, signal) {
    const response = await request(`/messages/${encodeURIComponent(messageId)}`, { signal });
    const updatedMessage = await response.json();
    if (signal?.aborted) return;
    setChatMessages((current) => {
      const index = current.findIndex((message) => message.id === updatedMessage.id);
      if (index < 0) return [...current, updatedMessage];
      const next = [...current]; next[index] = updatedMessage; return next;
    });
    if (updatedMessage.status === 'failed' && activeChatId === chatId) {
      setChatError('Не удалось получить ответ AI. Попробуйте отправить вопрос ещё раз.');
    }
  }
  async function openChat(chat) {
    setActiveChat(chat); setActiveChatId(chat.id); setChatMessages([]); setChatError('');
    setCurrentPage('chat');
    try {
      const response = await request(`/chats/${encodeURIComponent(chat.id)}`);
      setActiveChat(await response.json());
    } catch (err) { setChatError(err.message); }
    await loadChatMessages(chat.id);
  }
  async function deleteChat(chatId) {
    try {
      await request(`/chats/${encodeURIComponent(chatId)}`, { method: 'DELETE' });
      setChats((current) => current.filter((chat) => chat.id !== chatId));
      if (activeChatId === chatId) {
        setActiveChatId(''); setActiveChat(null); setChatMessages([]); setCurrentPage('history');
      }
    } catch (err) { setChatError(err.message); }
  }

  const visibleDocuments = useMemo(() => documents.filter((item) => (filter === 'all' || extension(item.filename) === filter) && item.filename.toLowerCase().includes(search.toLowerCase())), [documents, filter, search]);
  if (!session) return <Auth onAuthenticated={(userEmail) => { setEmail(userEmail); (localStorage.getItem(TOKEN_KEY) ? localStorage : sessionStorage).setItem('knowledge-hub-email', userEmail); setSession(readSession()); }} />;

  return <div className="app">
    <aside className={mobileMenu ? 'sidebar-open' : ''}>
      <a className="logo" href="#documents"><BrandMark />Knowledge Hub</a>
      <nav><a className={currentPage === 'documents' ? 'active' : ''} href="#documents" onClick={(event) => { event.preventDefault(); setCurrentPage('documents'); setMobileMenu(false); }}>▣ <span>Документы</span></a><a className={currentPage === 'chat' ? 'active' : ''} href="#chat" onClick={(event) => { event.preventDefault(); setCurrentPage('chat'); setMobileMenu(false); }}>◉ <span>Чат с AI</span></a><a className={currentPage === 'history' ? 'active' : ''} href="#history" onClick={(event) => { event.preventDefault(); setCurrentPage('history'); setMobileMenu(false); }}>◷ <span>История чатов</span></a><a className={currentPage === 'subscription' ? 'active' : ''} href="#subscription" onClick={(event) => { event.preventDefault(); setCurrentPage('subscription'); setMobileMenu(false); }}>◇ <span>Подписка</span></a>{isAdmin && <a className={currentPage === 'admin-requests' ? 'active' : ''} href="#admin-requests" onClick={(event) => { event.preventDefault(); setCurrentPage('admin-requests'); setMobileMenu(false); }}>✉ <span>Запросы</span></a>}<a className={currentPage === 'settings' ? 'active' : ''} href="#settings" onClick={(event) => { event.preventDefault(); setCurrentPage('settings'); setMobileMenu(false); }}>⚙ <span>Настройки</span></a></nav>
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
        <section className="chat-side"><div className="title-row"><h2>Чаты</h2><button className="small primary" disabled={chatBusy} onClick={createChat}>＋ Новый чат</button></div><input className="search" placeholder="⌕  Поиск чатов..." value={chatSearch} onChange={(event) => setChatSearch(event.target.value)} /><div id="chat-list">{chats.filter((chat) => chat.name.toLowerCase().includes(chatSearch.toLowerCase())).map((chat) => <div key={chat.id} className={`chat-row ${chat.id === activeChatId ? 'active' : ''}`}><button className="chat-select" onClick={() => openChat(chat)}><b>{chat.name}</b><small>{formatDate(chat.created_at)}</small></button><button className="chat-delete" title="Удалить чат" aria-label={`Удалить чат ${chat.name}`} onClick={() => deleteChat(chat.id)}>×</button></div>)}{chatLoading && <p className="empty">Загружаем чаты…</p>}{!chatLoading && !chats.length && !chatError && <p className="empty">Чатов пока нет</p>}</div></section>
        <section className="conversation"><div className="title-row"><div><h1>{activeChat?.name || 'Чат с AI'}</h1><p>{streamConnected ? 'Подключено · ответы формируются по вашим документам' : activeChatId ? 'Подключаемся к чату…' : 'Ответы формируются по вашим документам'}</p></div></div>
          {chatError && <div className="error-banner" role="alert"><span>{chatError}</span><button onClick={() => setChatError('')} aria-label="Закрыть">×</button></div>}
          <div id="messages" className="messages">{!activeChatId && <p className="empty">Создайте новый чат, чтобы задать вопрос AI.</p>}{activeChatId && !chatMessages.length && !chatError && <p className="empty">Напишите вопрос по загруженным документам.</p>}{chatMessages.map((message) => <div className={`message ${message.role === 'user' ? 'user' : 'ai'} ${message.status === 'failed' ? 'message-failed' : ''}`} key={message.id}><strong>{message.role === 'assistant' ? 'Knowledge Hub AI' : 'Вы'}</strong>{message.status === 'pending' ? <span className="message-pending">Ответ готовится…</span> : message.status === 'failed' ? <span className="message-pending">Не удалось получить ответ.</span> : message.text}</div>)}</div>
          <form className="message-form" onSubmit={sendChatMessage}><input placeholder={!activeChatId ? 'Сначала создайте новый чат' : streamConnected ? 'Напишите сообщение...' : 'Подключаемся к чату…'} value={chatDraft} onChange={(event) => setChatDraft(event.target.value)} disabled={!activeChatId || !streamConnected || chatBusy} required /><button className="primary" aria-label="Отправить" disabled={!activeChatId || !streamConnected || chatBusy || !chatDraft.trim()}>{chatBusy ? '…' : '➤'}</button></form>
        </section>
      </div></main> : currentPage === 'history' ? <main className="page"><div className="title-row"><div><h1>История чатов</h1><p>Вернитесь к сохранённым обсуждениям</p></div><button className="primary" disabled={chatBusy} onClick={createChat}>＋ Новый чат</button></div><input className="search" placeholder="⌕  Поиск чатов..." value={historySearch} onChange={(event) => setHistorySearch(event.target.value)} />{chatError && <div className="error-banner" role="alert"><span>{chatError}</span><button onClick={() => setChatError('')} aria-label="Закрыть">×</button></div>}<div className="history-list">{chats.filter((chat) => chat.name.toLowerCase().includes(historySearch.toLowerCase())).map((chat) => <article className="history-item history-entry" key={chat.id}><span className="history-clock">◷</span><div className="history-description"><b>{chat.name}</b><span>Создан {formatDate(chat.created_at)}</span></div><button className="outline history-open" onClick={() => openChat(chat)}>Открыть чат</button><button className="chat-delete" title="Удалить чат" aria-label={`Удалить чат ${chat.name}`} onClick={() => deleteChat(chat.id)}>×</button></article>)}{chatLoading && <p className="empty">Загружаем историю…</p>}{!chatLoading && !chats.length && !chatError && <p className="empty">История чатов пуста</p>}</div></main> : currentPage === 'subscription' ? <SubscriptionPage isAdmin={isAdmin} userId={tokenUserId} /> : currentPage === 'admin-requests' && isAdmin ? <AdminRequestsPage /> : <section className="page settings-page" id="settings"><h1>Настройки</h1><div className="settings-card palette-settings"><h3>Цветовое оформление</h3><p>Выберите палитру для всех страниц. Выбор сохранится на этом устройстве.</p><div className="palette-grid">{PALETTES.map((item) => <button key={item.id} type="button" className={`palette-option ${palette === item.id ? 'selected' : ''}`} aria-pressed={palette === item.id} onClick={() => changePalette(item.id)}><span className="palette-swatches" aria-hidden="true">{item.colors.map((color) => <i key={color} style={{ backgroundColor: color }} />)}</span><span className="palette-name">{item.name}</span>{palette === item.id && <span className="palette-check" aria-label="Выбрана">✓</span>}</button>)}</div><p className="theme-toggle-label">Режим интерфейса</p><button className="outline" onClick={changeTheme}>{theme === 'light' ? 'Светлый режим' : 'Тёмный режим'} · нажмите, чтобы переключить</button></div><div className="settings-card"><h3>Аккаунт</h3><p>{email}</p><button className="outline" onClick={logout}>Выйти из аккаунта</button></div></section>}
    </section>

    {selected && <div className="modal" onMouseDown={(event) => { if (event.target === event.currentTarget) setSelected(null); }}><section className="modal-card detail-card"><button className="close" onClick={() => setSelected(null)} aria-label="Закрыть">×</button><h2>{selected.filename}</h2><p className="muted">Загружен {formatDate(selected.created_at)}</p><div className="detail-preview"><span className={`doc-icon ${extension(selected.filename)}`}>{extension(selected.filename).toUpperCase()}</span></div><div className="meta"><div><small>Тип файла</small>{selected.content_type}</div><div><small>Размер</small>{formatSize(selected.size_bytes)}</div><div><small>Статус</small>{statusText(selected.status)}</div><div><small>Дата загрузки</small>{formatDate(selected.created_at)}</div></div><div className="modal-actions"><button className="primary" onClick={() => download(selected)}>⇩ Скачать файл</button></div></section></div>}
    {uploadOpen && <div className="modal" onMouseDown={(event) => { if (event.target === event.currentTarget && !busy) setUploadOpen(false); }}><form className="modal-card" onSubmit={upload}><button type="button" className="close" onClick={() => setUploadOpen(false)} aria-label="Закрыть">×</button><h2>Загрузить документ</h2><label className="drop-zone" onDragOver={(event) => event.preventDefault()} onDrop={(event) => { event.preventDefault(); const dropped = event.dataTransfer.files[0]; if (dropped) setFile(dropped); }}>⇧<strong>Перетащите файл сюда</strong><span>или выберите на компьютере</span><small>Поддерживаются PDF, DOCX, TXT<br />Максимальный размер: 20 МиБ</small><input type="file" accept=".pdf,.docx,.txt" hidden onChange={(event) => setFile(event.target.files[0] || null)} /></label>{file && <div className="selected-file">◉ {file.name} · {formatSize(file.size)}</div>}{error && <p className="error-message" role="alert">{error}</p>}<div className="modal-actions"><button type="button" className="outline close" disabled={busy} onClick={() => setUploadOpen(false)}>Отмена</button><button className="primary" disabled={busy || !file}>{busy ? 'Загружаем…' : 'Загрузить'}</button></div></form></div>}
  </div>;
}

createRoot(document.getElementById('root')).render(<App />);

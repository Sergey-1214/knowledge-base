// Shortcuts for DOM queries.
const select = (selector) => document.querySelector(selector);
const selectAll = (selector) => [...document.querySelectorAll(selector)];

const STORAGE_KEYS = {
  documents: "knowledge-hub-documents",
  chats: "knowledge-hub-chats",
  theme: "knowledge-hub-theme",
  resetCompleted: "knowledge-hub-account-storage-migrated",
};

// Remove the demonstration data left by versions created before this cleanup.
// This block runs once and does not remove the user's saved theme.
if (!localStorage.getItem(STORAGE_KEYS.resetCompleted)) {
  localStorage.removeItem("docs");
  localStorage.removeItem("chats");
  localStorage.removeItem(STORAGE_KEYS.documents);
  localStorage.removeItem(STORAGE_KEYS.chats);
  localStorage.setItem(STORAGE_KEYS.resetCompleted, "true");
}

const DEFAULT_DOCUMENTS = [];
const DEFAULT_CHATS = [];

// Application state. Data is stored separately for each email address.
let currentAccountEmail = "";
let documents = [];
let chats = [];
let selectedFilter = "all";
let activeChatIndex = 0;
let pendingUploadFile = null;

function load(key, fallback) {
  try {
    return JSON.parse(localStorage.getItem(key)) || fallback;
  } catch {
    return fallback;
  }
}

function accountStorageKey(resource) {
  return `knowledge-hub:${encodeURIComponent(currentAccountEmail)}:${resource}`;
}

function openAccount(email) {
  currentAccountEmail = email.trim().toLowerCase();
  documents = load(accountStorageKey("documents"), DEFAULT_DOCUMENTS);
  chats = load(accountStorageKey("chats"), DEFAULT_CHATS);
  activeChatIndex = 0;
}

function saveData() {
  if (!currentAccountEmail) return;
  localStorage.setItem(
    accountStorageKey("documents"),
    JSON.stringify(documents),
  );
  localStorage.setItem(accountStorageKey("chats"), JSON.stringify(chats));
}

function documentIcon(type) {
  return `<span class="doc-icon ${type}">${type.toUpperCase()}</span>`;
}

function documentStatus(status) {
  const modifier =
    status === "Готово" ? "" : status === "Ошибка" ? "error" : "processing";
  return `<span class="status ${modifier}">${status}</span>`;
}

function renderDocuments() {
  const searchText = select("#search").value.toLowerCase();
  const visibleDocuments = documents.filter((document) => {
    const matchesType =
      selectedFilter === "all" || document.type === selectedFilter;
    const matchesSearch = document.name.toLowerCase().includes(searchText);
    return matchesType && matchesSearch;
  });

  select("#document-list").innerHTML = visibleDocuments.length
    ? visibleDocuments
        .map(
          (document) => `
            <article class="document" data-name="${encodeURIComponent(document.name)}">
              ${documentIcon(document.type)}
              <div class="doc-info">
                <strong>${document.name}</strong>
                <span>${document.type.toUpperCase()} · ${document.size} · ${document.date}</span>
              </div>
              ${documentStatus(document.status)}
              <button class="more" aria-label="Действия с документом">⋯</button>
            </article>`,
        )
        .join("")
    : '<p class="empty">Документы не найдены</p>';
}

function showPage(pageId) {
  selectAll(".page").forEach((page) => page.classList.add("hidden"));
  select(`#${pageId}`).classList.remove("hidden");

  selectAll("nav a").forEach((link) => {
    link.classList.toggle("active", link.dataset.page === pageId);
  });

  document.body.classList.remove("menu-open");
  if (pageId === "chat") renderChat();
  if (pageId === "history") renderHistory();
}

function showDocumentDetails(documentName) {
  const documentIndex = documents.findIndex(
    (document) => document.name === documentName,
  );
  const documentItem = documents[documentIndex];
  if (!documentItem) return;

  select("#details").innerHTML = `
    <button class="back">← Назад к документам</button>
    <div class="details-inner">
      <div class="title-row">
        <div><h1>${documentItem.name}</h1><p>Загружен ${documentItem.date}</p></div>
        ${documentStatus(documentItem.status)}
      </div>
      <div class="detail-preview">${documentIcon(documentItem.type)}</div>
      <div class="meta">
        <div><small>Тип файла</small>${documentItem.type.toUpperCase()}</div>
        <div><small>Размер</small>${documentItem.size}</div>
        <div><small>Статус</small>${documentItem.status}</div>
        <div><small>Дата загрузки</small>${documentItem.date}</div>
      </div>
      <div class="modal-actions" style="margin-top: 24px">
        <button class="outline" id="delete-document">Удалить</button>
        <button class="primary">⇩ Скачать</button>
      </div>
    </div>`;

  showPage("details");
  select(".back").onclick = () => showPage("documents");
  select("#delete-document").onclick = () => {
    documents.splice(documentIndex, 1);
    saveData();
    renderDocuments();
    showPage("documents");
  };
}

function renderChat() {
  const chat = chats[activeChatIndex];
  const messageInput = select("#message-form input");
  const sendButton = select("#message-form button");

  if (!chat) {
    select("#chat-title").textContent = "Чат с AI";
    select("#chat-list").innerHTML = '<p class="empty">Чатов пока нет</p>';
    select("#messages").innerHTML =
      '<p class="empty">Создайте новый чат, чтобы задать вопрос AI.</p>';
    messageInput.disabled = true;
    messageInput.placeholder = "Сначала создайте новый чат";
    sendButton.disabled = true;
    return;
  }

  messageInput.disabled = false;
  messageInput.placeholder = "Напишите сообщение...";
  sendButton.disabled = false;

  select("#chat-title").textContent = chat.name;
  select("#chat-list").innerHTML = chats
    .map(
      (item, index) => `
        <div class="chat-row ${index === activeChatIndex ? "active" : ""}" data-chat-index="${index}">
          <b>${item.name}</b><small>${item.date}</small>
        </div>`,
    )
    .join("");

  select("#messages").innerHTML = chat.messages
    .map(
      ([author, text]) => `
        <div class="message ${author}">
          <strong>${author === "ai" ? "Knowledge Hub AI" : "Вы"}</strong>${text}
        </div>`,
    )
    .join("");
  select("#messages").scrollTop = Number.MAX_SAFE_INTEGER;

  selectAll(".chat-row").forEach((row) => {
    row.onclick = () => {
      activeChatIndex = Number(row.dataset.chatIndex);
      renderChat();
    };
  });
}

function renderHistory() {
  select("#history-list").innerHTML = chats
    .map(
      (chat, index) => `
        <article class="history-item" data-chat-index="${index}">
          ◫
          <div><b>${chat.name}</b><span>Последнее сообщение: ${chat.date}</span></div>
          <small>${chat.messages.length} сообщений</small>⋯
        </article>`,
    )
    .join("");

  selectAll(".history-item").forEach((item) => {
    item.onclick = () => {
      activeChatIndex = Number(item.dataset.chatIndex);
      showPage("chat");
    };
  });
}

function createChat() {
  chats.unshift({
    name: "Новый чат",
    date: "Только что",
    messages: [["ai", "Здравствуйте! Чем могу помочь?"]],
  });
  activeChatIndex = 0;
  saveData();
  showPage("chat");
}

function toggleTheme() {
  const isLight = document.body.classList.toggle("light");
  select("#theme").textContent = isLight ? "☀" : "☾";
  localStorage.setItem(STORAGE_KEYS.theme, isLight ? "light" : "dark");
}

function openUploadModal() {
  select("#upload-modal").classList.remove("hidden");
}

function closeUploadModal() {
  select("#upload-modal").classList.add("hidden");
}

function setSelectedFile(file) {
  if (!file) return;
  pendingUploadFile = file;
  const selectedFile = select("#selected-file");
  selectedFile.textContent = `◫  ${file.name}`;
  selectedFile.classList.remove("hidden");
}

function addDocument(file) {
  if (!file) return false;
  const type = file.name.split(".").pop().toLowerCase();
  if (!["pdf", "docx", "txt"].includes(type)) {
    alert("Поддерживаются PDF, DOCX и TXT");
    return false;
  }

  documents.unshift({
    name: file.name,
    type,
    size: `${(file.size / 1024 / 1024).toFixed(1).replace(".", ",")} МБ`,
    date: "Только что",
    status: "Обрабатывается",
  });
  saveData();
  renderDocuments();
  return true;
}

function initializeAuthentication() {
  select("#login-form").onsubmit = (event) => {
    event.preventDefault();
    openAccount(event.currentTarget.querySelector('input[type="email"]').value);
    select("#auth").classList.add("hidden");
    select("#app").classList.remove("hidden");
    renderDocuments();
  };

  select("#register-form").onsubmit = (event) => {
    event.preventDefault();
    openAccount(event.currentTarget.querySelector('input[type="email"]').value);
    select("#auth").classList.add("hidden");
    select("#app").classList.remove("hidden");
    renderDocuments();
  };

  window.onhashchange = () => {
    const isRegistration = location.hash === "#register";
    select("#login-form").classList.toggle("hidden", isRegistration);
    select("#register-form").classList.toggle("hidden", !isRegistration);
  };
  window.onhashchange();
}

function initializeEventListeners() {
  selectAll("nav a").forEach(
    (link) => (link.onclick = () => showPage(link.dataset.page)),
  );
  select("#logout").onclick = () => {
    if (!confirm("Выйти из аккаунта?")) return;
    saveData();
    currentAccountEmail = "";
    documents = [];
    chats = [];
    select("#app").classList.add("hidden");
    select("#auth").classList.remove("hidden");
  };

  select("#theme").onclick = toggleTheme;
  select("#settings-theme").onclick = toggleTheme;
  select(".mobile-menu").onclick = () =>
    document.body.classList.toggle("menu-open");

  select("#search").oninput = renderDocuments;
  selectAll(".chip").forEach((chip) => {
    chip.onclick = () => {
      selectedFilter = chip.dataset.filter;
      selectAll(".chip").forEach((item) =>
        item.classList.toggle("active", item === chip),
      );
      renderDocuments();
    };
  });
  select("#document-list").onclick = (event) => {
    const row = event.target.closest(".document");
    if (row) showDocumentDetails(decodeURIComponent(row.dataset.name));
  };

  const fileInput = select("#file");
  const dropZone = select("#drop-zone");
  select("#open-upload").onclick = openUploadModal;
  selectAll(".close").forEach((button) => (button.onclick = closeUploadModal));
  select("#upload-modal").onclick = (event) => {
    if (event.target === event.currentTarget) closeUploadModal();
  };
  dropZone.onclick = () => fileInput.click();
  ["dragover", "drop"].forEach((eventName) => {
    dropZone.addEventListener(eventName, (event) => {
      event.preventDefault();
      if (eventName === "drop") setSelectedFile(event.dataTransfer.files[0]);
    });
  });
  fileInput.onchange = () => setSelectedFile(fileInput.files[0]);
  select("#upload-form").onsubmit = (event) => {
    event.preventDefault();
    if (!addDocument(pendingUploadFile)) return;
    event.currentTarget.reset();
    pendingUploadFile = null;
    select("#selected-file").classList.add("hidden");
    closeUploadModal();
  };

  select("#new-chat").onclick = createChat;
  select("#new-history-chat").onclick = createChat;
  select("#message-form").onsubmit = (event) => {
    event.preventDefault();
    const input = event.currentTarget.querySelector("input");
    const text = input.value.trim();
    if (!text) return;

    const chat = chats[activeChatIndex];
    if (!chat) return;
    chat.messages.push(["user", text]);
    chat.date = "Только что";
    input.value = "";
    renderChat();

    setTimeout(() => {
      chat.messages.push([
        "ai",
        "Я получил ваш вопрос. Для точного ответа сопоставлю его с выбранными документами.",
      ]);
      saveData();
      renderChat();
    }, 350);
  };
}

// Restore the saved theme before the first render.
if (localStorage.getItem(STORAGE_KEYS.theme) === "light") toggleTheme();

initializeAuthentication();
initializeEventListeners();

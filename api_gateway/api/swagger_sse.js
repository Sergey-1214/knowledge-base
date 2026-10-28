(() => {
  const form = document.getElementById("sse-form");
  const chatInput = document.getElementById("sse-chat-id");
  const tokenInput = document.getElementById("sse-token");
  const messageInput = document.getElementById("sse-message-id");
  const stopButton = document.getElementById("sse-stop");
  const status = document.getElementById("sse-status");
  const events = document.getElementById("sse-events");
  const panel = document.getElementById("sse-viewer");
  let controller = null;

  function mountViewer() {
    const path = document.querySelector('#swagger-ui .opblock-summary-path[data-path="/chats/{chatID}/events"]');
    const operation = path && path.closest(".opblock");
    if (!operation) return;
    operation.classList.add("sse-custom-operation");
    const body = operation.querySelector(".opblock-body");
    if (body && panel.parentElement !== body) body.prepend(panel);
  }

  const swaggerRoot = document.getElementById("swagger-ui");
  new MutationObserver(mountViewer).observe(swaggerRoot, { childList: true, subtree: true });
  mountViewer();

  function swaggerToken() {
    try {
      return window.swaggerUI.authSelectors.authorized().getIn(["bearerAuth", "value"]) || "";
    } catch (_) {
      return "";
    }
  }

  function log(message) {
    events.textContent = (events.textContent + message + "\n\n").slice(-100000);
    events.scrollTop = events.scrollHeight;
  }

  async function fetchMessage(messageID, token, signal) {
    const response = await fetch("/messages/" + encodeURIComponent(messageID), {
      headers: { Authorization: "Bearer " + token },
      signal,
    });
    if (!response.ok) {
      log("Message " + messageID + ": HTTP " + response.status + " " + (await response.text()).trim());
      return;
    }
    const message = await response.json();
    log("Assistant message " + message.id + " (" + message.status + "):\n" + (message.text || "(no answer yet)"));
  }

  async function handleFrame(frame, token, signal) {
    let eventType = "message";
    const data = [];
    for (const line of frame.split(/\r?\n/)) {
      if (line.startsWith(":")) {
        log(line.slice(1).trim());
      } else if (line.startsWith("event:")) {
        eventType = line.slice(6).trim();
      } else if (line.startsWith("data:")) {
        data.push(line.slice(5).trimStart());
      }
    }
    if (data.length === 0) return;
    const payload = data.join("\n");
    log(eventType + "\n" + payload);
    if (eventType === "message.ready" || eventType === "message.failed") {
      try {
        const messageID = JSON.parse(payload).message_id;
        if (messageID) await fetchMessage(messageID, token, signal);
      } catch (error) {
        if (error.name !== "AbortError") log("Could not load message: " + error.message);
      }
    }
  }

  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    if (controller) controller.abort();
    const chatID = chatInput.value.trim();
    const token = (tokenInput.value.trim() || swaggerToken()).replace(/^Bearer\s+/i, "");
    const messageID = messageInput.value.trim();
    if (!token) {
      status.textContent = "Authorize in Swagger UI or enter a Bearer token";
      return;
    }
    const current = new AbortController();
    controller = current;
    stopButton.disabled = false;
    status.textContent = "Connecting...";
    events.textContent = "";

    try {
      const response = await fetch("/chats/" + encodeURIComponent(chatID) + "/events", {
        headers: { Authorization: "Bearer " + token, Accept: "text/event-stream" },
        signal: current.signal,
      });
      if (!response.ok) throw new Error("HTTP " + response.status + ": " + (await response.text()).trim());
      if (!response.body) throw new Error("Browser does not support streaming responses");
      status.textContent = "Connected";
      if (messageID) await fetchMessage(messageID, token, current.signal);

      const reader = response.body.getReader();
      const decoder = new TextDecoder();
      let buffer = "";
      while (true) {
        const { value, done } = await reader.read();
        if (done) break;
        buffer += decoder.decode(value, { stream: true });
        let separator;
        while ((separator = /\r?\n\r?\n/.exec(buffer)) !== null) {
          const frame = buffer.slice(0, separator.index);
          buffer = buffer.slice(separator.index + separator[0].length);
          await handleFrame(frame, token, current.signal);
        }
      }
      status.textContent = "Stream closed";
    } catch (error) {
      if (error.name === "AbortError") {
        status.textContent = "Disconnected";
      } else {
        status.textContent = error.message;
        log(error.message);
      }
    } finally {
      if (controller === current) {
        controller = null;
        stopButton.disabled = true;
      }
    }
  });

  stopButton.addEventListener("click", () => {
    if (controller) controller.abort();
  });
})();

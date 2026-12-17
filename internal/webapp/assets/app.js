// Mailnook's web inbox and dashboard: message views, confirmations, local
// times and live updates over server-sent events. The pages work without it.
(() => {
    const inbox = document.querySelector(".inbox");

    const ago = (at) => {
        const seconds = Math.max(0, Math.round((Date.now() - at) / 1000));
        if (seconds < 60) return `${seconds}s ago`;
        if (seconds < 3600) return `${Math.floor(seconds / 60)} min ago`;
        return at.toDateString() === new Date().toDateString()
            ? at.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" })
            : at.toLocaleString([], { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" });
    };

    const localTimes = (root) => {
        for (const time of root.querySelectorAll("time[datetime]")) {
            const at = new Date(time.dateTime);
            time.title = at.toLocaleString();
            time.textContent = time.hasAttribute("data-full")
                ? at.toLocaleString()
                : time.hasAttribute("data-ago")
                    ? ago(at)
                    : at.toDateString() === new Date().toDateString()
                        ? at.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" })
                        : at.toLocaleDateString([], { month: "short", day: "numeric" });
        }
    };

    // The source loads once, when first shown, as text that can't run.
    const loadSource = async (source) => {
        const url = source.dataset.source;
        delete source.dataset.source;
        const res = await fetch(url);
        source.textContent = res.ok ? await res.text() : "The message source couldn't be loaded.";
    };

    const showView = (name) => {
        for (const tab of document.querySelectorAll("[data-view]")) {
            tab.setAttribute("aria-selected", String(tab.dataset.view === name));
        }
        for (const panel of document.querySelectorAll("[data-panel]")) {
            panel.hidden = panel.dataset.panel !== name;
            const source = panel.querySelector("[data-source]");
            if (!panel.hidden && source) loadSource(source);
        }
        for (const width of document.querySelectorAll(".widths")) width.hidden = name !== "html";
    };

    const firstView = document.querySelector("[data-view]");
    if (firstView) showView(firstView.dataset.view);

    document.addEventListener("click", (event) => {
        const view = event.target.closest("[data-view]");
        if (view) showView(view.dataset.view);

        const width = event.target.closest("[data-width]");
        if (width) {
            for (const button of document.querySelectorAll("[data-width]")) {
                button.setAttribute("aria-pressed", String(button === width));
            }
            document.querySelector(".frame").classList.toggle("mobile", width.dataset.width === "mobile");
        }

        const images = event.target.closest("[data-load-images]");
        if (images) {
            document.querySelector(".frame iframe").src = images.dataset.loadImages;
            images.closest("[data-images]").remove();
        }
    });

    document.addEventListener("submit", (event) => {
        const question = event.target.dataset.confirm;
        if (question && !window.confirm(question)) event.preventDefault();
    });

    localTimes(document);

    // Any change reloads the page's live parts: the tabs, the title, and the
    // list or the dashboard. A burst of changes reloads at most every 150ms,
    // and steady traffic still reloads.
    let pending;
    const refresh = () => {
        if (pending) return;
        pending = setTimeout(async () => {
            pending = undefined;
            const res = await fetch(location.href, { headers: { Accept: "text/html" } });
            if (!res.ok) {
                location.assign(inbox ? inbox.dataset.url : "/");
                return;
            }
            const next = new DOMParser().parseFromString(await res.text(), "text/html");
            for (const part of document.querySelectorAll("[data-live]")) {
                const fresh = next.getElementById(part.id);
                if (fresh) part.replaceWith(fresh);
            }
            localTimes(document);
            document.title = next.title;
        }, 150);
    };

    const live = new EventSource("/live");
    for (const kind of ["message.received", "message.deleted", "inbox.cleared", "session.failed"]) {
        live.addEventListener(kind, (event) => {
            // A refusal only changes the dashboard.
            if (kind === "session.failed" && inbox) return;
            const change = JSON.parse(event.data);
            const open = inbox && change.inbox === inbox.dataset.inbox && inbox.dataset.open !== "0" &&
                (kind === "inbox.cleared" || String(change.message_id) === inbox.dataset.open);
            if (open && kind !== "message.received") {
                location.assign(inbox.dataset.url);
                return;
            }
            refresh();
        });
    }

    // The dashboard's charts move each minute and its times age each second.
    if (document.querySelector(".dashboard")) {
        setInterval(() => localTimes(document), 1000);
        setInterval(refresh, 30000);
    }
})();

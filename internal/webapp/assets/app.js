// Mailnook's web inbox: message views, confirmations, local times and live
// updates over server-sent events. The page works without it.
(() => {
    const inbox = document.querySelector(".inbox");
    if (!inbox) return;

    const localTimes = (root) => {
        for (const time of root.querySelectorAll("time[datetime]")) {
            const at = new Date(time.dateTime);
            time.title = at.toLocaleString();
            time.textContent = time.hasAttribute("data-full")
                ? at.toLocaleString()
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

    // A change to this inbox reloads the page's live parts; a change to
    // another inbox only moves the counts in the tabs and the title.
    let pending;
    const refresh = () => {
        clearTimeout(pending);
        pending = setTimeout(async () => {
            const res = await fetch(location.href, { headers: { Accept: "text/html" } });
            if (!res.ok) {
                location.assign(inbox.dataset.url);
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
    for (const kind of ["message.received", "message.deleted", "inbox.cleared"]) {
        live.addEventListener(kind, (event) => {
            const change = JSON.parse(event.data);
            const open = change.inbox === inbox.dataset.inbox && inbox.dataset.open !== "0" &&
                (kind === "inbox.cleared" || String(change.message_id) === inbox.dataset.open);
            if (open && kind !== "message.received") {
                location.assign(inbox.dataset.url);
                return;
            }
            refresh();
        });
    }
})();

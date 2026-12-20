(function () {
  try {
    var storage = window.localStorage;
    function readJSON(key, fallback) {
      try {
        var raw = storage.getItem(key);
        return raw ? JSON.parse(raw) : fallback;
      } catch (e) {
        return fallback;
      }
    }
    var sessions = readJSON("hili.sessions.v1", []);
    if (!Array.isArray(sessions)) sessions = [];
    sessions = sessions.filter(function (s) { return s && s.token && s.account; });
    var uidRaw = storage.getItem("hili.current_uid.v1");
    var uid = uidRaw ? Number(uidRaw) : NaN;
    var current = Number.isFinite(uid)
      ? sessions.find(function (s) { return s.account.uid === uid; })
      : null;
    var token = current ? current.token : "";
    var profileId = "";
    if (current) {
      var selected = readJSON("hili.profiles.v1", {}) || {};
      var picked = selected[current.account.uid];
      var profiles = Array.isArray(current.profiles) ? current.profiles : [];
      if (picked && profiles.some(function (p) { return p.id === picked; })) profileId = picked;
      else profileId = current.default_profile_id || "";
    }
    var pending = [];
    function headers(t, p) {
      var h = { Accept: "application/json" };
      if (t) h.Authorization = "Bearer " + t;
      if (p) h["X-Profile-Id"] = p;
      return h;
    }
    function start(path, t, p) {
      if (typeof fetch !== "function") return;
      try {
        pending.push({
          path: path,
          token: t || "",
          profileId: p || "",
          res: fetch(path, { headers: headers(t, p) }),
        });
      } catch (e) {}
    }
    start("/api/site", "", "");
    if (token) start("/api/me", token, profileId);
    var pathname = location.pathname;
    var params = new URLSearchParams(location.search);
    if (pathname === "/") {
      var q = (params.get("q") || "").trim();
      var type = params.get("type") || "";
      if (!q && !type) {
        start("/api/videos?limit=24&offset=0" + (token ? "&include=continue" : ""), token, profileId);
      }
    } else if (!pathname.endsWith("/stats")) {
      var match = pathname.match(/^\/v\/(\d+)(?:\/|$)/);
      if (match && match[1] !== "0") start("/api/videos/" + match[1], "", "");
    }
    window.__hiliBoot = {
      take: function (path, t, p) {
        var tokenKey = t || "";
        var profileKey = p || "";
        for (var i = 0; i < pending.length; i++) {
          var item = pending[i];
          if (item.path === path && item.token === tokenKey && item.profileId === profileKey) {
            pending.splice(i, 1);
            return item.res;
          }
        }
        return null;
      },
    };
  } catch (e) {}
})();

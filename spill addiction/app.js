const currentUser = {
  name: "Spill Member",
  handle: "@spill_member",
  password: "password123",
  bio: "Sharing thoughts on Spill.",
  avatarMode: "initials",
  avatarUrl: "",
  coverMode: "rose-dusk",
  coverUrl: ""
};

const takenHandles = new Set(["@spill_member", "@comm_voice", "@admin", "@spill"]);

let followersListData = [
  { id: "f1", name: "Community Voice", handle: "@comm_voice", isFollowingBack: true },
  { id: "f2", name: "Daily Notes", handle: "@daily_notes", isFollowingBack: true },
  { id: "f3", name: "Design Corner", handle: "@design_corner", isFollowingBack: false }
];

let followingListData = [
  { id: "fg1", name: "Community Voice", handle: "@comm_voice", following: true },
  { id: "fg2", name: "Daily Notes", handle: "@daily_notes", following: true }
];

let blockedUsers = [];

let posts = [
  {
    id: "post-1",
    author: "Spill Member",
    handle: "@spill_member",
    isMine: true,
    body: "Testing out my own post controls—Delete moves it straight to Settings -> Deleted Posts.",
    likes: 3,
    liked: false
  },
  {
    id: "post-2",
    author: "Spill Member",
    handle: "@spill_member",
    isMine: true,
    body: "Customizing the cover background and avatar style feels so much more personal.",
    likes: 5,
    liked: false
  }
];

let deletedPostIds = [];
let hiddenForMeIds = [];
let activityHistory = [{ text: "Opened Profile", time: "Today" }];
let activeSettingsSubTab = "deleted";

function isHandleBlocked(handle) {
  const norm = handle.toLowerCase();
  return blockedUsers.some((u) => u.handle.toLowerCase() === norm);
}

function getActivePosts() {
  return posts.filter(
    (p) =>
      !deletedPostIds.includes(p.id) &&
      !hiddenForMeIds.includes(p.id) &&
      !isHandleBlocked(p.handle)
  );
}

function getDeletedPosts() {
  return posts.filter((p) => deletedPostIds.includes(p.id));
}

function getHiddenPosts() {
  return posts.filter(
    (p) =>
      !deletedPostIds.includes(p.id) &&
      hiddenForMeIds.includes(p.id) &&
      !isHandleBlocked(p.handle)
  );
}

function logHistory(actionText) {
  const now = new Date().toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
  activityHistory.unshift({ text: actionText, time: now });
}

function normalizeHandle(raw) {
  let clean = raw.trim().toLowerCase().replace(/\s+/g, "_");
  if (!clean) return "";
  if (!clean.startsWith("@")) clean = `@${clean}`;
  return clean;
}

function isHandleAvailable(candidateHandle) {
  const norm = normalizeHandle(candidateHandle);
  if (!norm || norm === "@") return { ok: false, reason: "Enter a valid @username." };
  if (norm === currentUser.handle.toLowerCase()) {
    return { ok: true, reason: `${norm} is your current username.` };
  }
  const usedInPosts = posts.some((p) => !p.isMine && p.handle.toLowerCase() === norm);
  if (takenHandles.has(norm) || usedInPosts) {
    return { ok: false, reason: `${norm} is already used and cannot be chosen.` };
  }
  return { ok: true, reason: `${norm} is available.` };
}

const setHandle = document.getElementById("setHandle");
const handleCheckMsg = document.getElementById("handleCheckMsg");

function updateHandleAvailabilityUI() {
  const status = isHandleAvailable(setHandle.value);
  handleCheckMsg.textContent = status.reason;
  handleCheckMsg.className = `handle-msg ${status.ok ? "available" : "taken"}`;
  return status;
}
setHandle.addEventListener("input", updateHandleAvailabilityUI);

function getAvatarMarkup(authorName, isCurrentUser) {
  const initial = (authorName || "?").trim().charAt(0).toUpperCase() || "?";
  const personSvg = `
    <svg viewBox="0 0 24 24" width="60%" height="60%" fill="none" stroke="currentColor" stroke-width="1.9">
      <circle cx="12" cy="8.5" r="3.5" />
      <path d="M5.5 19.5a6.5 6.5 0 0 1 13 0" />
    </svg>`;

  if (!isCurrentUser) return { extraClass: "", inner: escapeHtml(initial) };
  if (currentUser.avatarMode === "custom" && currentUser.avatarUrl) {
    return { extraClass: "", inner: `<img src="${escapeAttr(currentUser.avatarUrl)}" alt="Profile avatar" />` };
  }
  if (currentUser.avatarMode === "purple-person") return { extraClass: "is-purple", inner: personSvg };
  if (currentUser.avatarMode === "olive-person") return { extraClass: "is-olive", inner: personSvg };
  return { extraClass: "", inner: escapeHtml(initial) };
}

function renderProfileCover() {
  const coverEl = document.getElementById("profileCover");
  coverEl.className = "profile-cover";

  if (currentUser.coverMode === "custom" && currentUser.coverUrl) {
    coverEl.style.backgroundImage = `url("${escapeAttr(currentUser.coverUrl)}")`;
  } else {
    coverEl.style.backgroundImage = "";
    if (currentUser.coverMode && currentUser.coverMode !== "rose-dusk") {
      coverEl.classList.add(`cover-${currentUser.coverMode}`);
    }
  }

  document.querySelectorAll(".cover-choice").forEach((btn) => {
    btn.classList.toggle("active", btn.dataset.cover === currentUser.coverMode);
  });
}

function renderProfileHeader() {
  const visibleMineCount = String(getActivePosts().filter((p) => p.isMine).length);
  const followersCountStr = String(followersListData.length);
  const followingCountStr = String(followingListData.filter((u) => u.following).length);

  document.getElementById("profileName").textContent = currentUser.name;
  document.getElementById("profileHandle").textContent = currentUser.handle;
  document.getElementById("profileBio").textContent = currentUser.bio;
  document.getElementById("headerHandleTag").textContent = `#${currentUser.handle.replace(/^@/, "")}`;

  document.getElementById("profilePostCount").textContent = visibleMineCount;
  document.getElementById("followersCount").textContent = followersCountStr;
  document.getElementById("followingCount").textContent = followingCountStr;

  document.getElementById("leftMiniName").textContent = currentUser.name;
  document.getElementById("leftMiniHandle").textContent = currentUser.handle;
  document.getElementById("rightName").textContent = currentUser.name;
  document.getElementById("rightHandle").textContent = currentUser.handle;
  document.getElementById("rightFollowers").textContent = followersCountStr;
  document.getElementById("rightFollowing").textContent = followingCountStr;

  const av = getAvatarMarkup(currentUser.name, true);

  const mainAv = document.getElementById("profileAvatarLarge");
  mainAv.className = `avatar-profile ${av.extraClass}`.trim();
  mainAv.innerHTML = av.inner;

  const rightAv = document.getElementById("rightAvatar");
  rightAv.className = `avatar-lg ${av.extraClass}`.trim();
  rightAv.innerHTML = av.inner;

  const leftAv = document.getElementById("leftMiniAvatar");
  leftAv.className = `avatar-sm ${av.extraClass}`.trim();
  leftAv.innerHTML = av.inner;

  const mobAv = document.getElementById("mobileProfileAvatarBtn");
  mobAv.className = `mobile-avatar-btn ${av.extraClass}`.trim();
  mobAv.innerHTML = av.inner;

  renderProfileCover();

  document.getElementById("setName").value = currentUser.name;
  setHandle.value = currentUser.handle;
  document.getElementById("setBio").value = currentUser.bio;
  updateHandleAvailabilityUI();

  document.querySelectorAll(".avatar-choice").forEach((b) => {
    b.classList.toggle("active", b.dataset.avatar === currentUser.avatarMode);
  });
}

function blockAccount(name, handle) {
  const norm = handle.toLowerCase();
  if (norm === currentUser.handle.toLowerCase() || isHandleBlocked(norm)) return;

  const followerEntry = followersListData.find((f) => f.handle.toLowerCase() === norm);
  const followingEntry = followingListData.find((f) => f.handle.toLowerCase() === norm);

  blockedUsers.unshift({
    name: name || followerEntry?.name || followingEntry?.name || handle,
    handle,
    wasFollower: Boolean(followerEntry),
    wasFollowing: Boolean(followingEntry && followingEntry.following)
  });

  followersListData = followersListData.filter((f) => f.handle.toLowerCase() !== norm);
  followingListData = followingListData.filter((f) => f.handle.toLowerCase() !== norm);

  logHistory(`Blocked ${handle}`);
  refreshProfileSections();
}

function unblockAccount(handle) {
  const norm = handle.toLowerCase();
  const target = blockedUsers.find((u) => u.handle.toLowerCase() === norm);
  if (!target) return;

  blockedUsers = blockedUsers.filter((u) => u.handle.toLowerCase() !== norm);

  if (target.wasFollower && !followersListData.some((f) => f.handle.toLowerCase() === norm)) {
    followersListData.push({
      id: `f-${Date.now()}-${Math.random().toString(36).slice(2, 6)}`,
      name: target.name,
      handle: target.handle,
      isFollowingBack: target.wasFollowing
    });
  }

  if (target.wasFollowing && !followingListData.some((f) => f.handle.toLowerCase() === norm)) {
    followingListData.push({
      id: `fg-${Date.now()}-${Math.random().toString(36).slice(2, 6)}`,
      name: target.name,
      handle: target.handle,
      following: true
    });
  }

  logHistory(`Unblocked ${target.handle}`);
  refreshProfileSections();
}

function createPostCard(post) {
  const card = document.createElement("article");
  card.className = "post-card";
  const av = getAvatarMarkup(post.author, post.isMine);
  const likeLabel = post.liked ? "Liked" : "Like";

  const rightActionBtn = post.isMine
    ? `<button type="button" class="btn-danger-quiet" data-action="delete-post">Delete</button>`
    : `<button type="button" class="btn-quiet" data-action="hide-for-me">Not interested</button>`;

  card.innerHTML = `
    <div class="post-header">
      <div class="post-author-wrap">
        <div class="avatar ${av.extraClass}">${av.inner}</div>
        <div>
          <div class="post-author">${escapeHtml(post.author)}</div>
          <div class="post-handle">${escapeHtml(post.handle)}</div>
        </div>
      </div>
      <div class="post-header-actions">
        ${rightActionBtn}
      </div>
    </div>
    <p class="post-body">${escapeHtml(post.body)}</p>
    <div class="post-actions">
      <button type="button" class="action-btn ${post.liked ? "liked" : ""}" data-action="like">
        <svg class="heart-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" aria-hidden="true">
          <path d="M12 20.5l-1.45-1.32C5.4 14.5 2 11.4 2 7.6 2 4.5 4.42 2 7.5 2c1.74 0 3.41.81 4.5 2.09C13.09 2.81 14.76 2 16.5 2 19.58 2 22 4.5 22 7.6c0 3.8-3.4 6.9-8.55 11.58L12 20.5z" />
        </svg>
        <span>${likeLabel} (${post.likes})</span>
      </button>
    </div>
  `;

  card.querySelector('[data-action="like"]').addEventListener("click", () => {
    post.liked = !post.liked;
    post.likes += post.liked ? 1 : -1;
    logHistory(`${post.liked ? "Liked" : "Unliked"} ${post.handle}'s post`);
    refreshProfileSections();
  });

  const delBtn = card.querySelector('[data-action="delete-post"]');
  if (delBtn) {
    delBtn.addEventListener("click", () => {
      if (!deletedPostIds.includes(post.id)) deletedPostIds.unshift(post.id);
      logHistory(`Deleted post: "${post.body.slice(0, 32)}"`);
      refreshProfileSections();
    });
  }

  const hideBtn = card.querySelector('[data-action="hide-for-me"]');
  if (hideBtn) {
    hideBtn.addEventListener("click", () => {
      if (!hiddenForMeIds.includes(post.id)) hiddenForMeIds.unshift(post.id);
      logHistory(`Hid ${post.handle}'s post`);
      refreshProfileSections();
    });
  }

  return card;
}

function renderProfilePosts() {
  const container = document.getElementById("profilePosts");
  container.innerHTML = "";
  const mine = getActivePosts().filter((p) => p.isMine);
  if (mine.length === 0) {
    container.innerHTML = `<p class="muted">No active posts right now. Check Settings → Deleted Posts to restore a post.</p>`;
    return;
  }
  mine.forEach((p) => container.appendChild(createPostCard(p)));
}

function renderDeletedPosts() {
  const container = document.getElementById("deletedList");
  container.innerHTML = "";
  const deleted = getDeletedPosts();
  if (deleted.length === 0) {
    container.innerHTML = `<p class="muted">No deleted posts.</p>`;
    return;
  }
  deleted.forEach((post) => {
    const item = document.createElement("div");
    item.className = "comment-item";
    item.innerHTML = `
      <div class="row between">
        <div>
          <strong>${escapeHtml(post.handle)}</strong>
          <p class="muted">${escapeHtml(post.body)}</p>
        </div>
        <button type="button" class="btn-quiet">Restore</button>
      </div>
    `;
    item.querySelector("button").addEventListener("click", () => {
      deletedPostIds = deletedPostIds.filter((id) => id !== post.id);
      logHistory(`Restored deleted post`);
      refreshProfileSections();
    });
    container.appendChild(item);
  });
}

function renderHiddenPosts() {
  const container = document.getElementById("hiddenList");
  container.innerHTML = "";
  const hidden = getHiddenPosts();
  if (hidden.length === 0) {
    container.innerHTML = `<p class="muted">No posts hidden for you.</p>`;
    return;
  }
  hidden.forEach((post) => {
    const item = document.createElement("div");
    item.className = "comment-item";
    item.innerHTML = `
      <div class="row between">
        <div>
          <strong>${escapeHtml(post.handle)}</strong>
          <p class="muted">${escapeHtml(post.body)}</p>
        </div>
        <button type="button" class="btn-quiet">Unhide</button>
      </div>
    `;
    item.querySelector("button").addEventListener("click", () => {
      hiddenForMeIds = hiddenForMeIds.filter((id) => id !== post.id);
      logHistory(`Unhid ${post.handle}'s post`);
      refreshProfileSections();
    });
    container.appendChild(item);
  });
}

function renderFollowers() {
  const container = document.getElementById("followersList");
  container.innerHTML = "";
  if (followersListData.length === 0) {
    container.innerHTML = `<p class="muted">No followers yet.</p>`;
    return;
  }
  followersListData.forEach((person) => {
    const row = document.createElement("div");
    row.className = "follow-row";
    row.innerHTML = `
      <div class="post-author-wrap">
        <div class="avatar">${escapeHtml(person.name[0].toUpperCase())}</div>
        <div>
          <div class="post-author">${escapeHtml(person.name)}</div>
          <div class="post-handle">${escapeHtml(person.handle)}</div>
        </div>
      </div>
      <div class="follow-actions">
        <button type="button" data-role="follow" class="${person.isFollowingBack ? "btn-quiet" : "btn-primary"}">
          ${person.isFollowingBack ? "Following" : "Follow Back"}
        </button>
        <button type="button" data-role="block" class="btn-danger-quiet">Block</button>
      </div>
    `;
    row.querySelector('[data-role="follow"]').addEventListener("click", () => {
      person.isFollowingBack = !person.isFollowingBack;
      const existing = followingListData.find((f) => f.handle === person.handle);
      if (existing) existing.following = person.isFollowingBack;
      else if (person.isFollowingBack) {
        followingListData.push({ id: `fg-${Date.now()}`, name: person.name, handle: person.handle, following: true });
      }
      logHistory(`${person.isFollowingBack ? "Followed" : "Unfollowed"} ${person.handle}`);
      refreshProfileSections();
    });
    row.querySelector('[data-role="block"]').addEventListener("click", () => blockAccount(person.name, person.handle));
    container.appendChild(row);
  });
}

function renderFollowing() {
  const container = document.getElementById("followingList");
  container.innerHTML = "";
  const active = followingListData.filter((u) => u.following);
  if (active.length === 0) {
    container.innerHTML = `<p class="muted">You aren't following anyone right now.</p>`;
    return;
  }
  active.forEach((person) => {
    const row = document.createElement("div");
    row.className = "follow-row";
    row.innerHTML = `
      <div class="post-author-wrap">
        <div class="avatar">${escapeHtml(person.name[0].toUpperCase())}</div>
        <div>
          <div class="post-author">${escapeHtml(person.name)}</div>
          <div class="post-handle">${escapeHtml(person.handle)}</div>
        </div>
      </div>
      <div class="follow-actions">
        <button type="button" data-role="unfollow" class="btn-quiet">Following</button>
        <button type="button" data-role="block" class="btn-danger-quiet">Block</button>
      </div>
    `;
    row.querySelector('[data-role="unfollow"]').addEventListener("click", () => {
      person.following = false;
      const fm = followersListData.find((f) => f.handle === person.handle);
      if (fm) fm.isFollowingBack = false;
      logHistory(`Unfollowed ${person.handle}`);
      refreshProfileSections();
    });
    row.querySelector('[data-role="block"]').addEventListener("click", () => blockAccount(person.name, person.handle));
    container.appendChild(row);
  });
}

function renderBlockedUsers() {
  const container = document.getElementById("blockedList");
  container.innerHTML = "";
  if (blockedUsers.length === 0) {
    container.innerHTML = `<p class="muted">No blocked accounts.</p>`;
    return;
  }
  blockedUsers.forEach((person) => {
    const row = document.createElement("div");
    row.className = "follow-row";
    row.innerHTML = `
      <div class="post-author-wrap">
        <div class="avatar">${escapeHtml(person.name[0].toUpperCase())}</div>
        <div>
          <div class="post-author">${escapeHtml(person.name)}</div>
          <div class="post-handle">${escapeHtml(person.handle)}</div>
        </div>
      </div>
      <button type="button" class="btn-quiet">Unblock</button>
    `;
    row.querySelector("button").addEventListener("click", () => unblockAccount(person.handle));
    container.appendChild(row);
  });
}

function renderHistory() {
  const container = document.getElementById("historyList");
  container.innerHTML = "";
  if (activityHistory.length === 0) {
    container.innerHTML = `<p class="muted">No recent activity.</p>`;
    return;
  }
  activityHistory.forEach((entry) => {
    const row = document.createElement("div");
    row.className = "history-item";
    row.innerHTML = `<span>${escapeHtml(entry.text)}</span><span class="muted">${escapeHtml(entry.time)}</span>`;
    container.appendChild(row);
  });
}

function refreshProfileSections() {
  renderProfileHeader();
  renderProfilePosts();
  renderDeletedPosts();
  renderHiddenPosts();
  renderFollowers();
  renderFollowing();
  renderBlockedUsers();
  renderHistory();
}

function showView(viewName) {
  if (viewName !== "profile") stopAboutCelebration();
  document.querySelectorAll(".view").forEach((v) => v.classList.remove("active"));
  document.getElementById(`view-${viewName}`).classList.add("active");
}

function openSettingsSubTab(subTabName) {
  activeSettingsSubTab = subTabName;
  document.querySelectorAll(".settings-pill").forEach((btn) => {
    btn.classList.toggle("active", btn.dataset.stab === subTabName);
  });
  document.querySelectorAll(".stab-panel").forEach((panel) => {
    panel.classList.toggle("active", panel.id === `stab-${subTabName}`);
  });

  if (subTabName === "about") startAboutCelebration();
  else stopAboutCelebration();
}

function openProfileTab(tabName, options = {}) {
  showView("profile");

  document.querySelectorAll(".sub-tab").forEach((t) => t.classList.toggle("active", t.dataset.ptab === tabName));
  document.querySelectorAll(".side-nav-btn").forEach((t) => t.classList.toggle("active", t.dataset.ptab === tabName));
  document.querySelectorAll(".mobile-nav-btn").forEach((t) => t.classList.toggle("active", t.dataset.ptab === tabName));
  document.querySelectorAll(".ptab-panel").forEach((p) => p.classList.toggle("active", p.id === `ptab-${tabName}`));

  document.getElementById("statFollowersBtn").classList.toggle("active", tabName === "followers");
  document.getElementById("statFollowingBtn").classList.toggle("active", tabName === "following");
  document.getElementById("statPostsBtn").classList.toggle("active", tabName === "posts");
  document.getElementById("cornerFollowersBtn").classList.toggle("active", tabName === "followers");
  document.getElementById("cornerFollowingBtn").classList.toggle("active", tabName === "following");

  if (tabName === "settings") {
    const targetSub = options.settingsSubTab || "deleted";
    openSettingsSubTab(targetSub);
  } else {
    stopAboutCelebration();
  }

  if (options.scrollToPanel) {
    const targetPanel = document.getElementById(`ptab-${tabName}`);
    if (targetPanel) {
      requestAnimationFrame(() => {
        const y = targetPanel.getBoundingClientRect().top + window.scrollY - 28;
        window.scrollTo({ top: Math.max(0, y), behavior: "smooth" });
      });
    }
  }
}

document.querySelectorAll(".settings-pill").forEach((btn) => {
  btn.addEventListener("click", () => openSettingsSubTab(btn.dataset.stab));
});

document.getElementById("statFollowersBtn").addEventListener("click", () => openProfileTab("followers"));
document.getElementById("statFollowingBtn").addEventListener("click", () => openProfileTab("following"));
document.getElementById("statPostsBtn").addEventListener("click", () => openProfileTab("posts"));

// Right-rail "Your Corner" interactive triggers
document.getElementById("cornerFollowersBtn").addEventListener("click", () =>
  openProfileTab("followers", { scrollToPanel: true })
);
document.getElementById("cornerFollowingBtn").addEventListener("click", () =>
  openProfileTab("following", { scrollToPanel: true })
);
document.getElementById("cornerEditProfileBtn").addEventListener("click", () =>
  openProfileTab("edit-profile", { scrollToPanel: true })
);

document.getElementById("mobileProfileAvatarBtn").addEventListener("click", () =>
  openProfileTab("edit-profile", { scrollToPanel: true })
);

document.querySelectorAll(".sub-tab, .side-nav-btn, .mobile-nav-btn").forEach((btn) => {
  btn.addEventListener("click", () => openProfileTab(btn.dataset.ptab));
});

document.getElementById("openPasswordPageBtn").addEventListener("click", () => {
  document.getElementById("passwordStatus").textContent = "";
  document.getElementById("origPassword").value = "";
  document.getElementById("newPassword").value = "";
  document.getElementById("confirmPassword").value = "";
  showView("password");
  window.scrollTo({ top: 0, behavior: "smooth" });
});

document.getElementById("backToEditProfileBtn").addEventListener("click", () =>
  openProfileTab("edit-profile")
);

document.getElementById("passwordForm").addEventListener("submit", (e) => {
  e.preventDefault();
  const orig = document.getElementById("origPassword");
  const next = document.getElementById("newPassword");
  const conf = document.getElementById("confirmPassword");
  const status = document.getElementById("passwordStatus");

  if (orig.value !== currentUser.password) {
    status.textContent = "Original password is incorrect.";
    return;
  }
  if (next.value !== conf.value) {
    status.textContent = "New password and confirmation do not match.";
    return;
  }
  currentUser.password = next.value;
  orig.value = "";
  next.value = "";
  conf.value = "";
  status.textContent = "Password updated successfully.";
  logHistory("Changed account password");
});

document.querySelectorAll(".avatar-choice").forEach((btn) => {
  btn.addEventListener("click", () => {
    currentUser.avatarMode = btn.dataset.avatar;
    refreshProfileSections();
  });
});

document.getElementById("avatarFileInput").addEventListener("change", (e) => {
  const file = e.target.files && e.target.files[0];
  if (!file || !file.type.startsWith("image/")) return;
  currentUser.avatarUrl = URL.createObjectURL(file);
  currentUser.avatarMode = "custom";
  refreshProfileSections();
});

document.querySelectorAll(".cover-choice").forEach((btn) => {
  btn.addEventListener("click", () => {
    currentUser.coverMode = btn.dataset.cover;
    currentUser.coverUrl = "";
    renderProfileCover();
  });
});

document.getElementById("coverFileInput").addEventListener("change", (e) => {
  const file = e.target.files && e.target.files[0];
  if (!file || !file.type.startsWith("image/")) return;
  currentUser.coverUrl = URL.createObjectURL(file);
  currentUser.coverMode = "custom";
  renderProfileCover();
});

document.getElementById("editProfileForm").addEventListener("submit", (e) => {
  e.preventDefault();
  const nameVal = document.getElementById("setName").value.trim();
  const normHandle = normalizeHandle(setHandle.value);
  const check = updateHandleAvailabilityUI();
  const status = document.getElementById("editProfileStatus");

  if (!nameVal) return;
  if (!check.ok) {
    status.textContent = "Cannot save: that username is already used or invalid.";
    return;
  }

  takenHandles.delete(currentUser.handle.toLowerCase());
  currentUser.name = nameVal;
  currentUser.handle = normHandle;
  currentUser.bio = document.getElementById("setBio").value.trim();
  takenHandles.add(currentUser.handle.toLowerCase());

  posts.forEach((p) => {
    if (p.isMine) {
      p.author = currentUser.name;
      p.handle = currentUser.handle;
    }
  });

  logHistory(`Updated profile (${currentUser.handle})`);
  status.textContent = "Changes saved.";
  refreshProfileSections();
});

document.getElementById("clearHistoryBtn").addEventListener("click", () => {
  activityHistory = [];
  renderHistory();
});

document.getElementById("feedbackForm").addEventListener("submit", (e) => {
  e.preventDefault();
  const type = document.getElementById("feedbackType").value;
  const msgEl = document.getElementById("feedbackText");
  const msg = msgEl.value.trim();
  if (!msg) return;
  logHistory(`Sent ${type}: "${msg.slice(0, 32)}"`);
  msgEl.value = "";
  document.getElementById("feedbackStatus").textContent = "Message sent. Thank you for your feedback!";
});

// Fireworks & Sprinkles (ONLY when About Us is selected)
const dimOverlay = document.getElementById("aboutDimOverlay");
const introCanvas = document.getElementById("introFireworksCanvas");
const introCtx = introCanvas.getContext("2d");
const sideCanvas = document.getElementById("sideFireworksCanvas");
const sideCtx = sideCanvas.getContext("2d");

const fireworkPalette = ["#ff5c8a", "#6b5ce7", "#2ec4b6", "#ffbe0b", "#fb5607", "#8ac926", "#3a86ff"];

let introParticles = [];
let introRaf = null;
let introHideTimer = null;

let sideSparks = [];
let sideRaf = null;
let sideBurstInterval = null;
let isAboutTabActive = false;

function resizeFireworkCanvases() {
  introCanvas.width = window.innerWidth;
  introCanvas.height = window.innerHeight;
  sideCanvas.width = window.innerWidth;
  sideCanvas.height = window.innerHeight;
}
window.addEventListener("resize", resizeFireworkCanvases);
resizeFireworkCanvases();

function createBurstAt(targetArray, cx, cy, count = 28, includeSprinkles = false) {
  for (let i = 0; i < count; i++) {
    const angle = (Math.PI * 2 * i) / count + (Math.random() - 0.5) * 0.25;
    const speed = 2.2 + Math.random() * 5.2;
    const isSprinkle = includeSprinkles && i % 2 === 1;
    targetArray.push({
      x: cx,
      y: cy,
      vx: Math.cos(angle) * speed,
      vy: Math.sin(angle) * speed,
      color: fireworkPalette[Math.floor(Math.random() * fireworkPalette.length)],
      size: isSprinkle ? 4.5 + Math.random() * 2.8 : 2.2 + Math.random() * 2.4,
      isSprinkle,
      rot: Math.random() * Math.PI * 2,
      vRot: (Math.random() - 0.5) * 0.22,
      alpha: 1,
      decay: 0.016 + Math.random() * 0.012
    });
  }
}

function stepIntroFireworks() {
  introCtx.clearRect(0, 0, introCanvas.width, introCanvas.height);

  introParticles.forEach((p) => {
    p.x += p.vx;
    p.y += p.vy;
    p.vy += p.isSprinkle ? 0.085 : 0.065;
    p.vx *= 0.985;
    p.rot += p.vRot;
    p.alpha -= p.decay;

    if (p.alpha > 0) {
      introCtx.save();
      introCtx.globalAlpha = Math.max(0, p.alpha);
      introCtx.translate(p.x, p.y);
      introCtx.rotate(p.rot);
      introCtx.fillStyle = p.color;

      if (p.isSprinkle) {
        introCtx.fillRect(-p.size, -p.size * 0.45, p.size * 2, p.size * 0.9);
      } else {
        introCtx.beginPath();
        introCtx.arc(0, 0, p.size, 0, Math.PI * 2);
        introCtx.fill();
      }
      introCtx.restore();
    }
  });

  introParticles = introParticles.filter((p) => p.alpha > 0);
  if (introParticles.length > 0 && dimOverlay.classList.contains("active")) {
    introRaf = requestAnimationFrame(stepIntroFireworks);
  } else {
    introCtx.clearRect(0, 0, introCanvas.width, introCanvas.height);
    introRaf = null;
  }
}

function triggerDarkenedFireworksIntro() {
  clearTimeout(introHideTimer);
  cancelAnimationFrame(introRaf);
  introParticles = [];
  introCtx.clearRect(0, 0, introCanvas.width, introCanvas.height);

  dimOverlay.classList.add("active");
  dimOverlay.setAttribute("aria-hidden", "false");

  const w = introCanvas.width;
  const h = introCanvas.height;

  createBurstAt(introParticles, w * 0.26, h * 0.36, 36, true);
  createBurstAt(introParticles, w * 0.74, h * 0.36, 36, true);
  setTimeout(() => {
    if (dimOverlay.classList.contains("active")) {
      createBurstAt(introParticles, w * 0.5, h * 0.32, 38, true);
    }
  }, 320);

  stepIntroFireworks();

  // Fireworks, sprinkles, and dark screen disappear together so side fireworks stay visible on About Us
  introHideTimer = setTimeout(() => {
    dimOverlay.classList.remove("active");
    dimOverlay.setAttribute("aria-hidden", "true");
    introParticles = [];
    cancelAnimationFrame(introRaf);
    introCtx.clearRect(0, 0, introCanvas.width, introCanvas.height);
  }, 1550);
}

function popSideFireworksPair() {
  if (!isAboutTabActive) return;
  const w = sideCanvas.width;
  const h = sideCanvas.height;
  const leftX = w > 920 ? Math.max(70, (w - 710) * 0.25) : 56;
  const rightX = w > 920 ? Math.min(w - 70, w - (w - 710) * 0.25) : w - 56;
  const yPos = h * (0.28 + Math.random() * 0.42);

  createBurstAt(sideSparks, leftX, yPos, 22, false);
  createBurstAt(sideSparks, rightX, yPos + (Math.random() - 0.5) * 80, 22, false);
  if (!sideRaf) stepSideFireworks();
}

function stepSideFireworks() {
  sideCtx.clearRect(0, 0, sideCanvas.width, sideCanvas.height);
  sideSparks.forEach((sp) => {
    sp.x += sp.vx;
    sp.y += sp.vy;
    sp.vy += 0.065;
    sp.vx *= 0.985;
    sp.alpha -= sp.decay;
    if (sp.alpha > 0) {
      sideCtx.save();
      sideCtx.globalAlpha = Math.max(0, sp.alpha);
      sideCtx.fillStyle = sp.color;
      sideCtx.beginPath();
      sideCtx.arc(sp.x, sp.y, sp.size, 0, Math.PI * 2);
      sideCtx.fill();
      sideCtx.restore();
    }
  });
  sideSparks = sideSparks.filter((sp) => sp.alpha > 0);
  if (sideSparks.length > 0 || isAboutTabActive) {
    sideRaf = requestAnimationFrame(stepSideFireworks);
  } else {
    sideCtx.clearRect(0, 0, sideCanvas.width, sideCanvas.height);
    sideRaf = null;
  }
}

function startAboutCelebration() {
  isAboutTabActive = true;
  triggerDarkenedFireworksIntro();
  popSideFireworksPair();
  clearInterval(sideBurstInterval);
  sideBurstInterval = setInterval(popSideFireworksPair, 1450);
}

function stopAboutCelebration() {
  isAboutTabActive = false;
  clearInterval(sideBurstInterval);
  clearTimeout(introHideTimer);
  cancelAnimationFrame(introRaf);
  dimOverlay.classList.remove("active");
  dimOverlay.setAttribute("aria-hidden", "true");
  introParticles = [];
  introCtx.clearRect(0, 0, introCanvas.width, introCanvas.height);
}

document.getElementById("replaySideFireworksBtn").addEventListener("click", popSideFireworksPair);

function escapeHtml(str) {
  return String(str)
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

function escapeAttr(str) {
  return escapeHtml(str).replaceAll("'", "&#39;");
}

refreshProfileSections();


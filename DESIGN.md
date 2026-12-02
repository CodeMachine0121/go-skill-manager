# Skill Manager (`skillmgr`) — 系統設計文件 v3

> **定位**：AI Provider 之間的 **Skill 調和者**。所有 skill 集中放在家目錄的 `~/.skills/`，再以 symlink 讓 **Claude Code**、**Codex**、**Antigravity CLI** 共用同一份內容。一個 skill 只有一份，改一次三邊同時生效。

---

## 1. 核心模型

```text
                         Users
                           │  existing skills · GitHub repo
                           ▼
 ┌─ Providers ─────┐   ┌──────────────┐       ┌─ ~/.skills/ ─────────┐
 │ Claude Code     │◄──┤              │       │ skill-a/  SKILL.md   │
 │ Antigravity CLI │◄──┤ Skill Manager├──────►│ skill-b/  SKILL.md   │
 │ Codex           │◄──┤              │       │ ...                  │
 └────────┬────────┘   └──────────────┘       └──────────▲───────────┘
          │                                              │
          └───────────────── symlink ────────────────────┘
```

| 角色 | 說明 |
|---|---|
| **`~/.skills/`（Hub）** | 唯一存放 skill 內容的地方。從 repo 匯入的 skill 放在 plugin 資料夾（plugin folder）裡，這個資料夾就是該 repo 的 git clone，整個 repo 連同 `.git` 原樣保留；從 assistant 安裝的 plugin 來的 skill 放在只含共用檔案的 plugin 資料夾；其他 skill 各自一個資料夾。 |
| **Provider 目錄** | 只放指向 Hub 的 symlink，不放實體內容。 |
| **Skill Manager** | 負責把 skill 收進 Hub、建立 / 移除 provider 連結、列出狀態。 |

### 1.1 範圍

- **支援的 provider**：Claude Code、Codex、Antigravity CLI。
- **skill 與自動動作**：Plugin 取出其中的 skills，slash commands 轉成 skill；plugin 的 hooks（自動動作）在 skill 交給 assistant 時一併設定到該 assistant 的使用者層級設定（見 §4.4）；MCP、subagents 不處理，匯入時列出告知。
- **非目標（本版）**：Profile、project scope、MCP / subagents 的跨 provider 轉換。

---

## 2. Hub 目錄結構

```text
~/.skills/
├── my-notes/                 # owned, held alone: moved in from an assistant
│   └── SKILL.md
├── prd -> ~/workspace/.../sdd-skills/skills/prd   # linked: lives in a git repo
├── sdd-skills/               # plugin folder: a git clone of the plugin's repository, kept whole
│   ├── .git/                 #   its history and remote, as git clone made them
│   ├── scripts/jev_client.py #   shared files (every file of the clone outside the library's skills)
│   └── skills/
│       ├── clarify/          #   owned: a chosen skill, at its place in the repository
│       ├── contract/
│       └── visionize/        #   not chosen: in the clone, but not in the library
├── agent-skills/             # plugin folder of a plain repository (named after the repository)
│   ├── .git/
│   └── skills/react-best-practices/
├── sdd-skills--review/       # generated: converted from a slash command (held alone)
└── .skillmgr/                # metadata (dot-prefixed; never treated as a skill)
    ├── registry.json
    ├── lock                  # held by the one skillmgr changing the library
    ├── journal.json          # only while a change is in progress, or after one was interrupted
    └── downloads/            # clones that wait only while an import or update runs; none is kept here
```

**Plugin folder**：skill 的腳本常從自己的位置往上找 plugin 的共用檔案（例如 `Path(__file__).parents[3] / "scripts"`），所以 plugin 的結構要原樣保留。

- 從 marketplace plugin、一般 repo 匯入的 skill，放在 `~/.skills/<plugin>/<place>`；assistant 的連結仍以 skill 名稱命名（`~/.claude/skills/clarify → ~/.skills/sdd-skills/skills/clarify`）。
- **clone 什麼就是什麼**：從 repo 匯入時，plugin 資料夾就是那個 repo 的 `git clone`（完整歷史、`origin` remote 都在），整個 repo 原樣保留，可以直接在裡面用 `git log`、`git status`、`git diff`。`<place>` 是 skill 在 repo 裡的路徑；plugin 在 repo 的子資料夾時（marketplace 的 `git-subdir`、`owner/repo/tree/<ref>/<folder>`），skill 在 `~/.skills/<plugin>/<plugin 的資料夾>/<skill>`，自動動作的 `${CLAUDE_PLUGIN_ROOT}` 指向 plugin 的資料夾。同一個 repo 的兩個 plugin 各有一份 clone。
- 從 assistant 已安裝的 plugin 取來的 skill 放在 `~/.skills/<plugin>/<place>`，資料夾只含共用檔案與選的 skill（那不是 git repo）。
- 資料夾名稱 = plugin 名稱（一般 repo 用 repo 名稱）。名稱已被另一個來源或單獨放的 skill 使用時，詢問另一個名稱（`--plugin-as`）；沒人可問時不做任何變更。
- 沒選的 skill 留在 clone 裡，但不在 library 中、不連給任何 assistant。repo 本身就是一個 skill（根目錄有 `SKILL.md`）時，clone 就是那個 skill 的資料夾（單獨存放，`.git` 一併保留）。
- clone 只在匯入、更新進行中暫放在 `.skillmgr/downloads/`，用完即刪；不保留另一份快取。
- 匯入時只讀（不執行）skill 資料夾內的腳本，找出它們會用到、但連保留的 plugin 裡都沒有的檔案，在預覽、`ls`、TUI 上提示「will not find …」，不阻擋匯入。
- `update` 換上新的 clone，共用檔案一起更新；改過的共用檔案與改過的 skill 一樣預設保留。移除 plugin 的最後一個 skill 時，整個 plugin folder（連同 clone）一起刪除。
- 舊版單獨放的 skill 用 `skillmgr regroup` 搬進 plugin folder（先預覽，保留修改，來源連不到的略過）。

### 2.1 Hub 裡的三種 skill

| 類型 | 是什麼 | 來源 | 改內容 |
|---|---|---|---|
| **owned** | Hub 裡的實體資料夾 | 從 provider 目錄搬進來，或從 GitHub 匯入（在 repo 的 clone 裡） | 直接改 `~/.skills/<name>/`；在 clone 裡改，`git status` 看得到 |
| **linked** | Hub 裡的 symlink，指向外部資料夾 | 原檔位於 git repo、本機開發中的 plugin 等不能搬的地方 | 改原 repo，即時生效 |
| **generated** | skillmgr 產生的實體資料夾 | Plugin 的 slash command 轉換而來 | 由 `sync` 依來源重新產生，不建議手改 |

### 2.2 `registry.json`

```json
{
  "version": 3,
  "skills": {
    "clarify": {
      "kind": "owned",
      "origin": { "type": "provider", "provider": "claude", "path": "~/.claude/skills/clarify" },
      "providers": ["claude", "codex", "antigravity"]
    },
    "prd": {
      "kind": "linked",
      "target": "/Users/james/workspace/SideProjects/working_skills/sdd-skills/skills/prd",
      "providers": ["claude", "codex"]
    },
    "react-best-practices": {
      "kind": "owned",
      "origin": {
        "type": "github",
        "repo": "vercel-labs/agent-skills",
        "ref": "main",
        "commit": "9f8e7d6",
        "subpath": "skills/react-best-practices",
        "contentHash": "sha256:…"
      },
      "providers": ["claude", "antigravity"]
    },
    "red-green": {
      "kind": "owned",
      "origin": {
        "type": "repository",
        "repository": "https://github.com/bob/tdd-plugin.git",
        "reference": "v1.2",
        "commit": "2c4e6a8",
        "subpath": "plugins/tdd/skills/red-green",
        "bundle": "tdd",
        "bundlePath": "plugins/tdd",
        "marketplace": "https://github.com/alice/market.git",
        "marketplaceReference": "",
        "contentHash": "sha256:…"
      },
      "providers": ["claude"]
    },
    "sdd-skills--review": {
      "kind": "generated",
      "origin": { "type": "command", "file": "/Users/james/.../sdd-skills/commands/review.md", "sourceHash": "sha256:…" },
      "providers": ["codex"]
    },
    "tools--deploy": {
      "kind": "generated",
      "origin": { "type": "command", "repository": "https://github.com/team/tools.git", "subpath": "commands/deploy.md", "sourceHash": "sha256:…" },
      "providers": ["claude"]
    }
  },
  "managedLinks": [
    { "provider": "claude", "path": "~/.claude/skills/clarify", "target": "~/.skills/clarify" }
  ]
}
```

`managedLinks` 記錄 skillmgr 建立的每一條 symlink，移除時只動這份清單內的項目。

放在 plugin folder 的 skill 另記 `"plugin": "sdd-skills", "place": "skills/clarify"`；registry 頂層的 `"plugins": { "sdd-skills": { "source": "…", "contentHash": "sha256:…" } }` 記下 plugin folder 屬於哪個來源，以及共用檔案最後寫入時的指紋。`contentHash` 也把「檔案可否執行」算進去；舊版紀錄（不含可否執行）仍視為相符。

plugin folder 是 repo 的 clone 時，另記 `"commit"`（skillmgr checkout 的 commit）、`"root"`（plugin 在 clone 裡的資料夾，plugin 就是整個 repo 時省略），以及 `"offered"`（那個 commit 時 plugin 提供的所有 skill 位置，選了沒選都算）。`update` 用 `offered` 分辨「repo 新增的 skill」與「當初沒選的 skill」。沒有 `commit` 的 plugin folder 是舊版留下的複本（只有選的 skill 與共用檔案、沒有 `.git`），下一次 `update` 會把它換成 clone。

從 marketplace 的 plugin 匯入的 skill，`repository` / `reference` / `commit` 記的是 **plugin 所在的 repo**，另外記下 `marketplace`（與其 `marketplaceReference`）、plugin 名稱 `bundle`，以及 plugin 在 repo 內的資料夾 `bundlePath`；`update` 靠這些重新讀 marketplace、找到 plugin 現在的位置。

由 repo 的 slash command 產生的 skill 記下 command 在 repo 裡的位置 `subpath`（不記檔案路徑：匯入用的 clone 用完即刪），`update` 從新的 clone 讀它。舊版記在 `.skillmgr/cache/` 裡的檔案路徑，`update` 換算成 `subpath`。

---

## 3. Provider 掛載方式

| Provider | 連結位置 | 方式 | 備註 |
|---|---|---|---|
| Claude Code | `~/.claude/skills/<name>` → `~/.skills/<name>` | 目錄 symlink | 會跟隨 symlink |
| Codex | `~/.agents/skills/<name>` → `~/.skills/<name>` | 目錄 symlink | 會跟隨 symlink。`~/.codex/skills` 已 deprecated，不寫入；同名 skill 若兩處都有會重複出現，`ls` 會提示 |
| Antigravity CLI | `~/.gemini/config/skills/<name>` → `~/.skills/<name>` | 目錄 symlink *(2026-12-02 實機驗證支援)* | 實測 `agy` 1.5.21 會跟隨 `~/.gemini/config/skills/` 下的目錄 symlink（含指向 plugin folder 子路徑的連結），不需改用 `skills.json` |

### 3.1 相容性：讓一份 SKILL.md 三邊都能讀

| 規則 | 原因 | owned / generated | linked |
|---|---|---|---|
| frontmatter 必須有 `name` | Codex 必要欄位 | 匯入時自動補上（= 資料夾名） | 不能改原檔 → 對 Codex 標示 `⚠ incompatible`，並提示可改為 owned |
| frontmatter 必須有 `description` | 三家都需要它來觸發 skill | 缺少時要求使用者輸入 | 同上 |
| `name` 與資料夾名一致、lowercase-hyphen | 避免各家解析不一致 | 匯入時檢查，不符則要求改名 | 以資料夾名為準 |
| Claude 專屬欄位（`allowed-tools`、`context`…） | 其他 provider 會忽略 | 保留不動，`ls --details` 顯示 INFO | 同左 |
| 內文提到 `Bash`、`AskUserQuestion` 等工具名稱 | 模型通常能語意對應 | 不改寫，顯示 INFO | 同左 |

---

## 4. 新增 Skill 的兩種方式

### 4.1 方式一：收編既有 skill

使用者直接輸入 skill 名稱，或從畫面上列出的 skill 中選一個，決定要不要同步到 `~/.skills` 讓其他 provider 也能用。

```bash
skillmgr add clarify                 # by name
skillmgr add                         # pick from a list (unmanaged skills found in provider dirs)
skillmgr add ~/path/to/skill-repo    # a local path
```

**名稱解析**：依序搜尋三個 provider 的 skill 目錄與已安裝 plugin 內的 skills；有多個同名候選時列出讓使用者選。

**搬移規則**（依原檔位置決定）：

| 原檔狀況 | 動作 | Hub 結果 |
|---|---|---|
| Provider 目錄裡的實體資料夾（例：`~/.claude/skills/foo/`） | **一律搬進** `~/.skills/foo/`，原位置換成指向 Hub 的 symlink。資料夾本身是 git repo 時連同 `.git` 整個搬過去，在 Hub 裡繼續當專案用；provider 目錄位於 git repo 內（例如 dotfiles）時也照搬，那個 repo 會看到資料夾換成連結 | owned |
| Provider 目錄裡的 symlink（例：指向某個 repo） | 不搬；`~/.skills/foo` 指向原 symlink 的最終目標，provider 連結改指向 Hub | linked |
| `skillmgr add ./folder` 指定的資料夾（開發中的 plugin、專案） | 不搬；`~/.skills/foo` → 原路徑 | linked |
| Provider 原生 plugin 安裝的 skill（例：`~/.claude/plugins/...`） | 不搬。Plugin 來自本機路徑 → linked 到該路徑；否則複製一份 | linked / owned |

搬移完成後詢問要連到哪些 provider；原本所在的 provider 自動保持連結。若原 skill 是透過 provider 的 plugin 系統提供，就不再對該 provider 建連結，避免重複載入。

**搬移的安全性**：
- 同一個檔案系統用 `rename`（原子操作）；跨檔案系統則「複製 → 比對 hash → 原檔以一次 `rename` 移到旁邊 → 刪除」，原檔要嘛完整留在原處，要嘛只剩已驗證的複本。
- 每一步開始前先把「回復所需的現況」寫入操作日誌（`.skillmgr/journal.json`，落盤後才動手），失敗時當場回滾；程序被中斷時日誌留下，之後的變更一律拒絕並提示執行 `skillmgr sync`，由 `sync` 依日誌從最後一步往回回滾。不會留下「原檔已刪、連結未建」的狀態。
- 同一時間只有一個 skillmgr 能變更 library（`.skillmgr/lock`）；另一個最多等 30 秒，之後回報 library 忙碌中。
- `skillmgr remove <name> --restore` 可把 owned skill 搬回原位置。

### 4.2 方式二：從 GitHub 匯入

```bash
skillmgr add vercel-labs/agent-skills
skillmgr add https://github.com/vercel-labs/agent-skills/tree/main/skills
```

```mermaid
sequenceDiagram
    actor U as User
    participant S as skillmgr
    participant G as GitHub
    U->>S: skillmgr add owner/repo
    S->>G: git clone (whole history) → ~/.skills/.skillmgr/downloads/
    S->>S: detect skills (static scan only)
    alt no skill found
        S-->>U: explain what was checked, remove the clone
    else skills found
        S-->>U: list skills + compatibility notes
        U->>S: select skills
        S->>S: keep the clone whole as ~/.skills/<plugin>/ (.git included), normalize frontmatter
        U->>S: select providers
        S->>S: create symlinks, remove the download
    end
```

**偵測規則**（依序，可同時成立）：

| 偵測到 | 判定 |
|---|---|
| 根目錄 `SKILL.md` | 單一 skill |
| `skills/*/SKILL.md`、`.claude/skills/*`、`.agents/skills/*`，或深度 ≤ 3 的 `*/SKILL.md` | Skill 集合 |
| `.claude-plugin/plugin.json`、`.codex-plugin/`、`.antigravity-plugin/`、`gemini-extension.json` | Plugin：取出 skills 與 commands |
| `.claude-plugin/marketplace.json`、`.agents/plugins/marketplace.json`（至少列出一個 plugin） | Marketplace：先列出 plugin 讓使用者選（見下） |
| 以上皆無 | 不是 skill repo，報錯並刪掉 clone |

掃描排除 `.git`、`node_modules`、`vendor`，只做靜態分析，不執行 repo 內任何程式。

**Marketplace**：清單上的 plugin 可以放在 marketplace 自己的 repo 裡（字串路徑），也可以放在別處：`{"source":"github","repo":…}`、`{"source":"url","url":…}`、`{"source":"git-subdir","url"|"repo":…,"path":…}`，皆可加 `ref` 或 `sha`（`sha` 優先）。

1. 所有 marketplace 都先列 plugin（名稱、說明、位置）讓使用者勾選，預設全選；指令可用 `--plugins` 事先指定，沒辦法詢問時全部都收。不是 git repo 的來源（例如 `npm`）列出但不能選，標示「not supported」。
2. 只下載勾選的 plugin，同一個位置（repo + ref）只下載一次；指回 marketplace 自己 repo 的 plugin 不再下載。
3. 勾選的 plugin 本身又是 marketplace：不往下找，提示另外匯入那個 repo。
4. 有 plugin 下載不到：詢問「略過它們」或「取消匯入」；沒辦法詢問（含 `--yes`）就整次取消；全部都下載不到直接取消。
5. 之後與一般匯入相同：挑 skill / slash command、選 provider、預覽、套用。不同 plugin 的同名 skill 照同名規則處理。

**更新**：`skillmgr update` 重新 clone 一份（只是檢查或預覽時只抓最新一個 commit），逐一比對：

- **換上新的 clone**：plugin 資料夾整個換成新 clone（`.git` 一起換），一次完成、可回滾（§4 搬移的安全性）。舊資料夾在新的完整之後才刪。
- **使用者改過的內容**（hash 與紀錄不同）：列出差異並詢問要覆蓋、保留或略過。保留的 skill 或共用檔案疊回新 clone，在 `git status` 裡就是使用者自己的修改；只更新單一 skill（`update <skill>`）時，同資料夾的其他 skill 也照這樣保留原樣。
- **repo 新增的 skill**：plugin 現在提供、但上次記錄的 `offered` 裡沒有的 skill，一起收進 library，連到這個 plugin 目前給過的每個 assistant；預覽標示「new · will be added」。可以略過（TUI 按 `space`、CLI 用 `--skip`），略過的之後不再提示。名稱已被 library 其他 skill 使用的，略過並提示用 `--as` 另外匯入。`update <skill>` 不收新的 skill。
- **使用者自己的 commit**：clone 的 HEAD 不是 skillmgr 記錄的 commit（使用者在裡面 commit 或 checkout 了別的）時，整個資料夾不動，告知用 git 自己更新。
- **舊版的複本**：沒有 `.git` 的 plugin 資料夾換成 clone（預覽提示「would become a clone of its repository」），改過的共用檔案疊回。舊版沒記錄 `offered`，所以 repo 裡所有還不在 library 的 skill 都會列為新的，可在預覽中略過。

從 marketplace 來的 skill 每次都**先讀 marketplace 現在的清單**：plugin 換了位置或固定到別的版本就跟著換（並提示 `tdd moved to …` / `tdd now follows v1.0 instead of …`）；plugin 不在清單上就保留 Hub 裡的那份並告知；marketplace 或 plugin 的 repo 連不到則告知、不更動。

### 4.3 Plugin 的處理

| 元件 | 處理 |
|---|---|
| `skills/*/SKILL.md` | 收進 Hub。本機 plugin → linked；GitHub plugin → owned（在 repo 的 clone 裡） |
| `commands/*.md` | 轉成 generated skill，命名為 `<plugin>--<command>`：`description` 沿用 command 的 description；`$ARGUMENTS` / `$1` 等佔位符改寫為「使用者在指令後提供的參數」的文字說明 |
| `hooks/hooks.json` | 自動動作：隨 plugin 資料夾保留，skill 交給 assistant 時設定到該 assistant（見 §4.4） |
| `.mcp.json`、`agents/`、`CLAUDE.md`、LSP 等 | 不處理，匯入時列出「以下元件未納入」 |

### 4.4 Plugin 的自動動作（hooks）

Plugin 作者以 Claude Code 的形式寫一次自動動作（`hooks/hooks.json`），skillmgr 依各 assistant 的方式設定在**使用者層級**，從不碰專案層級設定。

- **何時存在**：某 assistant 只要還連著該 plugin 的任一 skill，就有它的自動動作；最後一個 skill 拿走或從 library 移除時移除。該 assistant 若已用自己的 plugin 機制裝了同名 plugin，則不重複設定。
- **一律列在預覽中**：每個「將啟用 / 將變更 / 將關閉 / 將補回 / 將移除殘留 / 不會生效（原因）」都與 skill 的變更列在同一個預覽（`add`、`remove`、`update` 會詢問；`link` / `unlink` 由開發者指定 assistant 即視為同意，可用 `--dry-run` 先看）。
- **同步方式**：每次變更都在最後以「library 變更後應有的狀態」對照「各 assistant 設定裡 skillmgr 寫過的部分」重新計算（reconcile），所以 add、link、unlink、remove、update、regroup、sync 自動一致。使用者手動改過的部分在更新時以 plugin 版本取代，預覽會註明。
- **只動自己的**：Claude Code 與 Codex 以指令開頭的 `CLAUDE_PLUGIN_ROOT='<plugin 資料夾>' ` 辨識；Antigravity 以具名 hook `skillmgr:<plugin 資料夾>` 辨識。registry 的 `plugins.<folder>.automaticActions` 記下每個 assistant 上次寫入的指紋，用來分辨手動修改。

| Assistant | 設定檔 | 做法 |
|---|---|---|
| Claude Code | `~/.claude/settings.json` 的 `hooks` | 原樣寫入，`${CLAUDE_PLUGIN_ROOT}` 換成 plugin 資料夾 |
| Codex | `~/.codex/hooks.json` | 同形；工具時機經 `skillmgr relay codex`，把 `apply_patch` 拆成每個檔案一次 `Write`/`Edit` 呼叫。Codex 需使用者在 `/hooks` 信任後才執行，skillmgr 會提醒 |
| Antigravity | `~/.gemini/config/hooks.json` | 全部經 `skillmgr relay antigravity` 轉換呼叫與回覆；工具後回報的問題排入佇列，在下一次 `PreInvocation` 交給 assistant。沒有對應時機或工具的自動動作標示「不會生效」 |

`skillmgr relay` 只在 assistant 呼叫時執行作者的指令（與 assistant 直接安裝 plugin 時相同），管理 library 時從不執行 plugin 的任何內容。

---

## 5. 清單檢視

`skillmgr ls` 列出 Hub 裡的每個 skill，以及三個 provider 目錄中**還沒納入 Hub** 的 skill（方便接著 `add`）。

### 5.1 狀態符號

| 符號 | 意義 |
|---|---|
| `✓` | 已透過 Hub 連結 |
| `●` | Provider 本身就有，但不是透過 Hub（尚未納管） |
| `·` | 沒有 |
| `⚠` | 無法在此 provider 使用（例如 linked skill 缺 `name`，Codex 讀不到） |
| `✗` | 連結失效 |

### 5.2 範例

```text
$ skillmgr ls
SKILL                   STORED IN      CLAUDE  CODEX  AGY
clarify                 ■ library      ✓       ✓      ✓
prd                     □ outside      ✓       ⚠      ·
my-notes                ● Claude Code  ✓       ✓      ·
sdd-skills--review      ■ library      ·       ✓      ·

Not in library (take one in with `skillmgr add <name>`):
pdf                     ● Codex        ·       ●      ·

4 in library · 1 not in library
```

**STORED IN**：skill 的本體在哪裡，而不是它的種類（種類 owned / linked / generated 在 TUI 展開列與 `--json` 的 `kind`）。
- `■ library`：在 `~/.skills`（owned、generated），assistant 看到的都是連結。
- `□ outside`：linked 到 library 與 assistant 之外的資料夾（專案、開發中的 plugin）；TUI 顯示其路徑。
- `● <assistant>`：在該 assistant 自己的 skill 資料夾。主要是還沒收編的 skill；舊版收編、仍以 linked 方式留在 assistant 資料夾的 skill 也會這樣顯示（資料夾本身是連到別處的 symlink 也算），用 `remove <name> --restore` 再 `add <name>` 即可改為搬進 Hub。
- `--json` 另有 `storage`（`library` / `outside` / `assistant`）與 `storedBy`。

篩選：`--missing codex`、`--provider claude`、`--unmanaged`、`--json`。

### 5.3 TUI

`skillmgr`（不帶參數）或 `skillmgr tui` 開啟矩陣。版面以「一個 Hub 供應多個 provider」為核心：provider 是畫面上方的色塊卡片，同時當作矩陣的欄位標題；選中的 skill 直接在該列下方展開細節，不另開側邊面板。不用外框分區，靠底色、留白與分區標題。

```text
 ◆ skillmgr  ~/.skills                      [4 in hub] [2 not in hub] [1 need attention]

                                ▄▄▄▄▄▄▄▄▄▄▄▄▄ ▄▄▄▄▄▄▄▄▄▄▄▄▄ ▄▄▄▄▄▄▄▄▄▄▄▄▄
                                 Claude Code   Codex         Antigravity
                                 3/4 █████░░   2/4 ████░░░   2/4 ████░░░
                                ▀▀▀▀▀▀▀▀▀▀▀▀▀ ▀▀▀▀▀▀▀▀▀▀▀▀▀ ▀▀▀▀▀▀▀▀▀▀▀▀▀
 IN HUB · 4
 clarify             owned            ✓             ✓             ✓
▌prd                 linked           ✓            [⚠]            ·
▌  ~/workspace/sdd-skills/skills/prd linked       can't read    not linked
▌  Turn a confirmed brief into a PRD              can't link
▌  ! mentions tool names of one assistant: Bash (Claude Code)
 react-best-practices owned           ✓             ·             ✓

 NOT IN HUB · 2   enter adopts one into the hub
 my-notes                             ●             ·             ·

 ✓ connect Codex: ~/.agents/skills/clarify → ~/.skills/clarify
 [a] link all  [u] unlink all  [←→] assistant  [/] filter  [f] show  [g] import  [?] help
```

- **標題列**：Hub 路徑，以及「在 Hub 中 / 不在 Hub 中 / 需要注意」的彩色計數。
- **provider 卡片**：每個 provider 一個主色；顯示「已連結數 / Hub 總數」與長條；目前選中的欄位整張卡片填色。
- **狀態格**：`✓ ● ⚠ ✗` 是帶底色的小方塊（綠 / 藍 / 黃 / 紅），`·` 為灰色；游標所在的格子實心反白。
- **展開列**：選中的 skill 下方顯示內容路徑（linked 為原始位置）、來源 repo 與 description、每個 provider 的狀態文字、游標欄位上按鍵會做什麼，以及 notes。
- **捲動與尺寸**：依終端機大小排版，列表超出時捲動並顯示「↑ / ↓ N more」；寬度不到 84 欄時欄位變窄，卡片只顯示 provider 代號。
- **底部**：一行操作結果（成功綠色、失敗紅色，下一次按鍵後清除）或篩選狀態；沒有其他訊息時，若背景檢查發現有新版，顯示「N update(s) available · press U」；一行依目前選取內容變化的按鍵提示。
- **背景檢查**：開畫面、按 `r`、或出現新的更新來源時，逐一以 dry-run 檢查每個來源有沒有新版；不會阻擋操作，也不改動任何東西。

按鍵：

| 按鍵 | 動作 |
|---|---|
| `↑↓` / `jk`、`←→` / `hl` / `tab` | 選 skill、選 provider |
| `space` | 在 Hub skill 的格子上建立 / 移除連結 |
| `a` / `u` | 連到所有 provider / 從所有 provider 移除（先顯示計畫再確認） |
| `enter` | 收編「not in hub」的 skill：多個 provider 都有時先選來源，再顯示計畫，按 `y` 才搬移 |
| `d` | 移除 Hub skill（同 `remove`）：先選「刪除」（linked 只移出 Hub、保留原資料夾）或「搬回原 provider」（同 `--restore`），再顯示計畫，按 `y` 才執行 |
| `g` | 匯入精靈：Repository → Skills（勾選，已在 Hub 的不可選）→ Assistants（勾選要連結的 provider）→ Review（dry-run 計畫）→ Enter 匯入 |
| `U` | 更新 plugin：卡片列出所有更新來源（marketplace 的每個 plugin，或一般 repo 各一項）與狀態（update available / up to date / checking… / unreachable / no longer listed），有新版或新 skill 的預設勾選 → Enter 預覽每個 skill 的變化（改過的 skill 標「you edited it · kept」，預設保留，`space` 改成覆蓋，`d` 看哪些檔案不同；repo 新增的 skill 標「new · will be added」，預設收進來，`space` 改成略過）→ Enter 套用 |
| `p` | Plugin 卡片：列出 library 持有 skill 的每個 plugin（見 §5.4），可整個 plugin 移除、給予 / 取回某個 provider、或更新 |
| `/`、`f`、`esc` | 名稱篩選；循環「全部 / 需要注意 / 目前 provider 缺少的」；清除篩選 |
| `?`、`r`、`q` | 按鍵說明卡、重新整理（並重新檢查更新）、離開 |

確認、匯入精靈、更新、plugin 與說明都是浮在矩陣上方的置中卡片，背景淡化。

### 5.4 Plugin 卡片

**哪些 skill 屬於同一個 plugin**（唯一規則在 `hub.NewPluginIdentityVo`）：

- 放在 plugin 資料夾裡的 skill 屬於該資料夾的 plugin，以資料夾名稱稱呼。
- 單獨存放（held alone）的 skill 屬於它來源的 plugin：從 repository 匯入的歸 marketplace plugin 或該 repository；從 assistant 安裝的 plugin 取來的歸該 plugin。
- Linked skill、由 slash command 產生的 skill，屬於包含它的 plugin 資料夾（有 plugin manifest 的資料夾）。
- 從 assistant 收編、或來自不是 plugin 的資料夾的 skill，不屬於任何 plugin，不列出。

**卡片內容**：上方是 plugin × provider 的表格，下方是選定 plugin 的詳情。

- **表格**：每個 plugin 一列 —— 名稱、來源（marketplace、`owner/repo`、`installed in <assistant>` 或資料夾路徑），以及每個 provider 一格，顯示它有該 plugin 的幾個 skill：`● 2/2` 全部（與矩陣的 linked 同色）、`◐ 1/2` 部分、`○ 0/2` 沒有；自動動作在該 provider 不會執行時，格子後加 `!`。選定的列加深底色、選定的格子以強調色反白。卡片寬度不足時省略來源欄（來源仍在詳情）。標題列右側顯示 plugin 與 skill 總數。
- **詳情**：`from` 來源與更新狀態（背景檢查結果：`↑ update available`、`✓ up to date`、`✗ cannot be reached`；未檢查或無法從 repository 更新時不顯示）、`kept` plugin 資料夾或 `held alone`、`skills` 全部 skill（plugin 資料夾之外單獨存放的標 `(held alone)`）、`actions` 各 provider 的自動動作狀態（不會執行時附上動作與原因）。
- **狀態列與按鍵**：動作完成後以一句話總結（`✓ Gave sdd-skills to Codex · 3 changes`）；按鍵列說明 `space` 對選定格子的作用（`give to Codex (2 skills)` 或 `take away from Claude Code`）。

沒有 plugin 時顯示 `No plugins in the library — press g to import one`。

| 按鍵 | 作用 |
|---|---|
| `↑↓`、`←→` | 選 plugin、選 provider |
| `space` | 把 plugin 給選定的 provider（只連還沒有的 skill，provider 自己有同名 skill 的略過並說明）；該 provider 已有全部 skill 時改為取回 |
| `d` | 移除整個 plugin：所有 skill（linked 只移出 Hub）、所有連結、plugin 資料夾與自動動作 |
| `U` | 開啟更新卡片，只勾選這個 plugin；已知為最新或無法連線時直接告知；從 assistant 安裝的 plugin 告知要在該 assistant 更新 |
| `esc` | 關閉卡片 |

每個動作都是一次預覽、一次確認、全有或全無（`hub` 的 `RemoveSkills` / `ConnectSkills` / `DisconnectSkills`）。

---

## 6. CLI 指令

```bash
skillmgr                              # TUI
skillmgr ls [--missing P] [--provider P] [--unmanaged] [--json]

skillmgr add [<name> | <path> | <owner/repo> | <github-url>]
             [--providers claude,codex,antigravity] [--as <new-name>] [--yes]
             [--plugins <plugin>,…]   # marketplace: plugins to take
             [--plugin-as <folder>]   # keep the plugin's skills in another plugin folder name

skillmgr link   <skill> --to   claude,codex,antigravity
skillmgr unlink <skill> --from codex
skillmgr link   --plugin <plugin> --to   codex    # every skill of a plugin, with its automatic actions
skillmgr unlink --plugin <plugin> --from claude

skillmgr remove <skill> [--restore]   # unlink everywhere; delete or move back
skillmgr remove --plugin <plugin> [--yes] [--dry-run]   # every skill, the plugin folder and its automatic actions
skillmgr update [<skill>] [--skip <skill>,…]   # newer clones, and the skills plugins added (marketplace skills follow the marketplace)
skillmgr sync                         # roll back an interrupted change, regenerate local commands, repair broken links
skillmgr regroup [--dry-run] [--yes]  # move skills held alone into their plugin folders
```

**`--plugin`**：以 plugin 名稱（plugin 資料夾名稱，或單獨存放 skill 的 plugin 名稱；一般 repository 也可用卡片上顯示的 `owner/repo`，如 `team/kit`）取代 skill 名稱；同時指定 skill 與 plugin 會被拒絕（`name a skill or a plugin, not both`），不認得的名稱回報 `<name> is not a plugin in the library`，兩個 plugin 同名時列出兩者與來源，請改用其 key。`--restore` 只能用於單一 skill。

**同名衝突**：Hub 已有同名 skill 時拒絕該 skill（其餘照常匯入），並提示以 `--as` 換名再匯入。不詢問、不覆蓋：腳本裡結果固定可預期；同一來源的新版本由 `update` 處理。

**`sync`**：先回滾中斷的變更（見 §4 搬移的安全性），清掉回收區、暫存區、未用完的下載，以及舊版的 `.skillmgr/cache/`，再修復：依 slash command 重建由**本機**資料夾 command 產生的 skill（從 repository 來的由 `update` 依新的 clone 重建）、忘掉資料夾已不存在的 skill（資料夾存在但讀不到時保留並說明；連同其最後一個 skill 一起消失的 plugin folder 一併刪除）、修復或移除 skillmgr 建立的連結。

---

## 7. 安全原則

1. **只刪自己建的連結**：`managedLinks` 外的任何檔案不刪、不覆蓋；目標位置已有非託管項目時報錯跳過。
2. **不搬開發者指定的資料夾與 plugin 裡的檔案**：`add ./folder` 指定的資料夾、assistant 目錄裡的 symlink 所指的位置、provider 安裝的 plugin 一律不搬（linked 或複製）。唯一會搬的是 assistant skill 目錄裡的實體資料夾，連同其中的 `.git` 整個搬進 Hub，原位置留下連結。
3. **搬移可回滾、可還原**：落盤的操作日誌（中斷後由 `sync` 回滾）+ `remove --restore`；同一時間只有一個 skillmgr 變更 library。
4. **不蓋掉使用者的 git 工作**：Hub 裡的 clone 有使用者自己的 commit（HEAD 不是 skillmgr 記錄的 commit）時，`update` 不換掉它；使用者改過的檔案預設保留，疊回新 clone 成為 git 看得到的修改。
5. **先預覽再寫入**：`add`、`remove`、`regroup` 預設顯示計畫並確認，`--yes` 跳過；`link` / `unlink` 是開發者明確指定 assistant 的單一動作，直接執行，可用 `--dry-run` 先看。
6. **不執行來源程式碼**：偵測與檢查皆為靜態分析。
7. **Plugin 名稱不能變成路徑**：plugin folder 名稱必須是單一、非隱藏的名稱，skill 在其中的位置不能往上跳出；否則拒絕，避免 `../` 之類的名稱把檔案寫到 `~/.skills` 外。
8. **設定檔只改自己的部分**：寫入 assistant 設定時只改寫 `hooks`（或 Antigravity 的具名 hook）那一個成員，其他內容一個位元組都不動；以落盤的暫存檔一次 `rename` 取代，保留權限，唯讀檔照樣拒絕。

---

## 8. 技術選型與專案骨架

**Go（`cobra` + `bubbletea` / `bubbles` / `lipgloss`）**：單一二進位、TUI 成熟、symlink 與檔案搬移處理乾淨。

Package by feature，完整規則見 [`.claude/rules/architecture.md`](.claude/rules/architecture.md)：

```text
skill-manager/
├── cmd/skillmgr/            # composition root (main.go, app.go)
├── internal/
│   ├── skill/               # SKILL.md frontmatter parse/normalize, compatibility checks
│   ├── provider/            # Claude Code / Codex / Antigravity paths, link rules, automatic-action forms
│   ├── hub/                 # ~/.skills, registry, lock, journal, link / unlink / remove, sync
│   ├── adoption/            # name resolution, move-or-link rules
│   ├── gitimport/           # URL parsing, clone, detect, update (newer clones, new skills); plugin commands → skill
│   ├── inventory/           # `ls` matrix
│   ├── plugins/             # library skills grouped by plugin; remove / give / take away a whole plugin
│   ├── relay/               # runtime hook relay for Codex / Antigravity automatic actions
│   ├── terminal/            # TTY prompter, assistant chooser, home-abbreviating writer, table writer
│   ├── cli/                 # root cobra command and `add` router
│   ├── tui/                 # Bubble Tea matrix
│   └── infrastructure/      # git proxy, registry repository, shell command proxy
├── test/                    # end-to-end tests against a temp $HOME
└── testdata/
```

測試一律在暫存的 `$HOME` 下執行；搬移與回滾以 fixture 驗證檔案系統最終狀態。

---

## 9. 路線圖

| 里程碑 | 內容 |
|---|---|
| **M1 — Hub 與收編** | `~/.skills` 與 registry；三個 provider 的掃描與 symlink；`add <name>`（搬移 / linked 規則、回滾）；`link` / `unlink` / `remove`；`ls`。實測 Antigravity 是否跟隨 symlink。 |
| **M2 — GitHub 匯入** | URL 解析、clone、偵測、選 skill 與 provider、`update`（含本機修改偵測）。 |
| **M3 — Plugin 與 TUI** | Plugin 取 skills、commands → skill、`sync`；Bubble Tea 矩陣。 |
| 之後 | Profile（一次切換一組 provider 連結）、project scope、MCP 的跨 provider 轉換。 |

---

## 10. 待驗證事項

| 項目 | 影響 | 時機 |
|---|---|---|
| ~~Antigravity 是否跟隨 symlink 的 skill 目錄~~ | 已驗證（2026-12-02，`agy` 1.5.21）：會跟隨 `~/.gemini/config/skills/` 的目錄 symlink，採用 symlink 即可 | M1（完成） |
| Codex 在 `~/.agents/skills` 與 `~/.codex/skills` 同名時的行為 | `ls` 的重複提示怎麼呈現 | M1 |
| 其他 provider 遇到 Claude 專屬 frontmatter 欄位是否會報錯 | 是否需要在 owned skill 中移除這些欄位 | M1 |
| Antigravity slash command 是否有參數佔位符 | commands → skill 的改寫方式 | M3 |

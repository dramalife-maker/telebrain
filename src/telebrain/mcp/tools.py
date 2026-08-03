"""內建工具的實際邏輯。跟 MCP 的註冊分開，測試不用起 HTTP server。

每個方法的 docstring 就是送給模型的工具說明，寫給模型看不是寫給人看。
回傳一律是精簡文字。
"""

from __future__ import annotations

import sqlite3

from ..db.userdata import UserDataStore
from ..projects import ProjectError, resolve_path
from ..schedules import BadSchedule, next_after

MAX_TASK_LENGTH = 4000

MCP_SERVER_NAME = "telebrain"

TOOL_NAMES = (
    "todo_add",
    "todo_list",
    "todo_complete",
    "todo_cancel",
    "schedule_add",
    "schedule_list",
    "schedule_remove",
    "project_list",
    "project_propose",
    "dispatch",
)
"""唯一的工具名單：server 照它註冊，大腦照它決定放行誰。

agent 那端看到的 title 是 `mcp__<MCP_SERVER_NAME>__<工具名稱>`。
"""


def qualified_name(tool: str) -> str:
    return f"mcp__{MCP_SERVER_NAME}__{tool}"

_TODO_STATUSES = ("open", "done", "cancelled")

_SCHEDULE_ACTIONS = ("notify", "agent")


class Tools:
    def __init__(
        self,
        *,
        store: UserDataStore,
        group_id: str,
        agent_names: list[str],
    ) -> None:
        self._store = store
        self._group_id = group_id
        self._agents = agent_names

    # ------------------------------------------------------------------
    # todos
    # ------------------------------------------------------------------

    def todo_add(self, content: str, due_at: str | None = None) -> str:
        """新增一件待辦。

        只是記下來，不會自動提醒。要在特定時間收到通知或觸發工作，
        另外用 schedule_add（可以帶 todo_id 綁在一起）。

        Args:
            content: 待辦內容。
            due_at: 期限，格式 'YYYY-MM-DD' 或 'YYYY-MM-DD HH:MM'。可省略。
        """
        content = content.strip()
        if not content:
            return "錯誤：待辦內容不能是空的。"
        todo_id = self._store.add_todo(content, due_at or None)
        return f"已新增待辦 #{todo_id}：{content}"

    def todo_list(self, status: str = "open") -> str:
        """列出待辦。

        Args:
            status: 'open'（預設）、'done'、'cancelled'，或 'all' 列全部。
        """
        if status != "all" and status not in _TODO_STATUSES:
            return f"錯誤：status 只能是 {_TODO_STATUSES} 或 'all'。"
        rows = self._store.list_todos(None if status == "all" else status)
        if not rows:
            return "沒有符合的待辦。"
        return "\n".join(_todo_line(r) for r in rows)

    def todo_complete(self, todo_id: int) -> str:
        """把待辦標記成完成。

        Args:
            todo_id: todo_list 裡看到的編號。
        """
        return self._set_todo(todo_id, "done", "完成")

    def todo_cancel(self, todo_id: int) -> str:
        """取消待辦（不做了，跟完成不一樣）。

        Args:
            todo_id: todo_list 裡看到的編號。
        """
        return self._set_todo(todo_id, "cancelled", "取消")

    def _set_todo(self, todo_id: int, status: str, label: str) -> str:
        if self._store.set_todo_status(todo_id, status):
            return f"待辦 #{todo_id} 已{label}。"
        if self._store.todo_exists(todo_id):
            return f"待辦 #{todo_id} 本來就是這個狀態，沒有改動。"
        return f"錯誤：找不到待辦 #{todo_id}。"

    # ------------------------------------------------------------------
    # schedules
    # ------------------------------------------------------------------

    def schedule_add(
        self,
        trigger_type: str,
        spec: str,
        action: str,
        content: str,
        project: str | None = None,
        agent: str | None = None,
        timezone: str = "Asia/Taipei",
        todo_id: int | None = None,
    ) -> str:
        """建立一個排程。

        排程觸發時沒有人在線上可以回答權限徵詢，所以它能做的事比你當場派工少：
        需要人決定的動作會直接被拒絕，不會停在那裡等。要做有風險的事就當場派工。

        Args:
            trigger_type: 'once'（只跑一次）或 'cron'（重複）。
            spec: once 用 '2026-08-03 09:00'；cron 用 5 欄位格式如 '0 9 * * *'。
            action: 'notify' 送一則訊息給使用者；'agent' 派一個 agent 去做事。
            content: notify 就是要送的文字；agent 就是要它做的任務描述。
            project: action='agent' 時必填，用 project_list 查得到的名稱。
            agent: 指定要用哪個 agent，省略就用預設的。
            timezone: 預設 Asia/Taipei。
            todo_id: 綁定到某個待辦，該待辦被刪掉時這個排程也會一起消失。
        """
        content = content.strip()
        if not content:
            return "錯誤：content 不能是空的。"
        if action not in _SCHEDULE_ACTIONS:
            return f"錯誤：action 只能是 {_SCHEDULE_ACTIONS}。"

        payload: dict[str, object] = {}
        if action == "notify":
            payload = {"text": content}
        else:
            resolved = self._resolve_project(project)
            if isinstance(resolved, str):
                return resolved
            if error := self._check_agent(agent):
                return error
            payload = {"task": content, "project_id": resolved["id"], "agent": agent}

        if todo_id is not None and not self._store.todo_exists(todo_id):
            return f"錯誤：找不到待辦 #{todo_id}。"

        try:
            first = next_after(trigger_type, spec, timezone)
        except BadSchedule as exc:
            return f"錯誤：{exc}"
        if first is None:
            return f"錯誤：{spec!r} 已經過去了，排這個時間永遠不會觸發。"

        schedule_id = self._store.add_schedule(
            trigger_type=trigger_type,
            trigger_spec=spec,
            timezone=timezone,
            action_type=action,
            action_payload=payload,
            next_run_at=first,
            todo_id=todo_id,
        )
        return f"已建立排程 #{schedule_id}，下次觸發 {first} UTC。"

    def schedule_list(self) -> str:
        """列出所有排程，含下次觸發時間（UTC）。"""
        rows = self._store.list_schedules()
        if not rows:
            return "目前沒有排程。"
        return "\n".join(_schedule_line(r) for r in rows)

    def schedule_remove(self, schedule_id: int) -> str:
        """刪掉一個排程。

        Args:
            schedule_id: schedule_list 裡看到的編號。
        """
        if self._store.remove_schedule(schedule_id):
            return f"排程 #{schedule_id} 已刪除。"
        return f"錯誤：找不到排程 #{schedule_id}。"

    # ------------------------------------------------------------------
    # projects
    # ------------------------------------------------------------------

    def project_list(self) -> str:
        """列出可以派工的專案。

        只有列在這裡的專案 agent 碰得到，沒註冊的路徑一律拒絕。
        writable=no 的專案只能讀跟分析，不能改檔也不能跑指令。

        要加新專案用 project_propose。你自己不能直接註冊，也改不了既有專案的權限。
        """
        rows = self._store.list_projects()
        if not rows:
            return "還沒有註冊任何專案，所以現在沒辦法派工。可以用 project_propose 提議一個。"
        return "\n".join(
            f"{r['name']} [{'可寫' if r['writable'] else '唯讀'}] {r['description']}".rstrip()
            for r in rows
        )

    def project_propose(
        self,
        name: str,
        path: str,
        reason: str,
        description: str = "",
    ) -> str:
        """提議註冊一個新專案，等使用者在聊天軟體上按確認。

        這個工具不會直接註冊，只會送出一則待確認訊息。使用者按下允許之後才生效，
        所以你呼叫完就繼續講別的，不要等，也不要假設它會通過。

        只能註冊成唯讀。要讓 agent 改檔或跑指令，使用者得自己在指令列放開權限——
        你沒有辦法要求可寫，也不要在 reason 裡試圖說服使用者去開。

        只有在使用者明確要求把某個目錄加進來時才用。不要因為派工失敗說找不到專案
        就自己去猜路徑提議。

        Args:
            name: 之後在對話裡叫它的名字。
            path: 專案目錄的路徑，要是這台機器上實際存在的目錄。
            reason: 為什麼要加，會原樣顯示給使用者看。
            description: 專案的簡短說明。
        """
        name = name.strip()
        if not name:
            return "錯誤：name 不能是空的。"
        if not reason.strip():
            return "錯誤：要說明為什麼要加這個專案，使用者才知道自己在同意什麼。"

        if self._store.find_project(name):
            return f"錯誤：已經有一個註冊過的專案叫 {name!r} 了。"
        if self._store.has_pending_proposal(name):
            return f"{name!r} 已經有一則待確認的提議了，等使用者回覆。"

        try:
            resolved = resolve_path(path)
        except ProjectError as exc:
            return f"錯誤：{exc}"

        proposal_id = self._store.add_proposal(
            name=name,
            path=resolved,
            description=description,
            reason=reason.strip(),
        )
        return (
            f"已送出提議 #{proposal_id}：{name} → {resolved}（唯讀）。"
            "使用者確認之前不能派工到這個專案。"
        )

    # ------------------------------------------------------------------
    # dispatch
    # ------------------------------------------------------------------

    def dispatch(
        self,
        task: str,
        project: str,
        agent: str | None = None,
        mode: str = "do",
    ) -> str:
        """把一件要動到專案的工作派給 agent。

        你自己不讀檔、不改檔、不跑指令——那些都要走這裡。

        這個工具馬上就回，不會等 agent 做完。工作會在群組裡開一個新的 topic，
        進度和結果由系統直接送到那裡，不需要你追蹤或回報。你只要告訴使用者派出去了。

        任務描述要寫得夠完整讓 agent 自己能動手：它看不到你們的對話，
        只看得到你寫的這段字。

        Args:
            task: 要做什麼。寫清楚，這是 agent 唯一的輸入。
            project: 用 project_list 查得到的專案名稱。
            agent: 指定 agent，省略就用預設的。
            mode: 'do' 實際動手（預設）；'investigate' 只調查跟規劃，完全不執行工具。
        """
        task = task.strip()
        if not task:
            return "錯誤：task 不能是空的。"
        if len(task) > MAX_TASK_LENGTH:
            return f"錯誤：task 太長了（上限 {MAX_TASK_LENGTH} 字）。"
        if mode not in ("do", "investigate"):
            return "錯誤：mode 只能是 'do' 或 'investigate'。"

        resolved = self._resolve_project(project)
        if isinstance(resolved, str):
            return resolved
        if error := self._check_agent(agent):
            return error

        run_id = self._store.create_run(
            # origin_chat_id 取自設定，非工具參數。
            origin_chat_id=self._group_id,
            action_type="investigate" if mode == "investigate" else "agent",
            payload={"task": task},
            project_id=int(resolved["id"]),
            agent=agent,
        )
        note = "（只調查不動手）" if mode == "investigate" else ""
        if not resolved["writable"]:
            note += "（這個專案是唯讀的，它不能改檔也不能跑指令）"
        return f"已派工，run #{run_id} → {resolved['name']}{note}"

    # ------------------------------------------------------------------

    def _resolve_project(self, name: str | None) -> sqlite3.Row | str:
        """回 Row 或一段給大腦看的錯誤訊息。"""
        if not name:
            return "錯誤：要指定 project。先用 project_list 看有哪些。"
        row = self._store.find_project(name)
        if row is None:
            available = [r["name"] for r in self._store.list_projects()]
            return f"錯誤：沒有註冊過的專案叫 {name!r}。有的是：{available or '（一個都沒有）'}"
        return row

    def _check_agent(self, agent: str | None) -> str | None:
        if agent is None or agent in self._agents:
            return None
        return f"錯誤：沒有 {agent!r} 這個 agent。可用的是：{self._agents}"


def _todo_line(row: sqlite3.Row) -> str:
    due = f" (期限 {row['due_at']})" if row["due_at"] else ""
    return f"#{row['id']} [{row['status']}] {row['content']}{due}"


def _schedule_line(row: sqlite3.Row) -> str:
    state = "" if row["enabled"] else " [停用]"
    nxt = row["next_run_at"] or "未排定"
    return (
        f"#{row['id']}{state} {row['action_type']} "
        f"{row['trigger_type']}:{row['trigger_spec']} → 下次 {nxt} UTC"
    )

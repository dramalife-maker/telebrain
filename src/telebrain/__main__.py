"""接線。

啟動順序：
    載設定 → 收屍 → 起 MCP 子行程 → 確認它就緒 → 起聊天 → 起大腦/工人/排程器

約束：必須確認 MCP 就緒（路徑與認證）；new_session 不會因 MCP URL 錯誤而失敗。
"""

from __future__ import annotations

import argparse
import asyncio
import contextlib
import logging
import subprocess
import sys
from pathlib import Path

import httpx

from .agents.acp import AcpBackend
from .agents.base import AgentBackend, McpServerRef
from .agents.profiles import get_profile
from .approvals import Approvals
from .brain import Brain, mcp_base_url
from .chat.base import ChatAdapter, IncomingMessage
from .chat.telegram import TelegramAdapter
from .config import Config, load
from .db.store import Store
from .executor import Executor
from .mcp.tools import MCP_SERVER_NAME
from .notion_reporter import resolve_notion_reporter_ref
from . import commands, logs, projects
from .scheduler import Scheduler
from .sessions import SessionRegistry

MCP_STARTUP_TIMEOUT = 30.0

log = logging.getLogger("telebrain")


def _detect_self_repo() -> Path:
    """telebrain 自己的原始碼根目錄。

    permissions.decide 的 is_self 特例靠比對這個路徑。
    """
    root = Path(__file__).resolve().parents[2]
    if not (root / "pyproject.toml").exists():
        raise RuntimeError(
            f"找不到 telebrain 自己的原始碼（猜的是 {root}）。"
            "請從 repo 的 checkout 執行——「改自己」的額外限制要靠這個路徑才生效。"
        )
    return root


async def _wait_for_mcp(
    url: str, token: str, timeout: float = MCP_STARTUP_TIMEOUT
) -> None:
    """等到 MCP server 就緒，並確認路徑跟認證都對。

    認證在路由之前，所以要兩次請求才問得出來：

        帶 token    /mcp → 400（body 亂寫）    其他路徑 → 404
        沒帶 token  一律 401
    """
    deadline = asyncio.get_running_loop().time() + timeout
    last = "還沒連上"
    async with httpx.AsyncClient() as client:
        while asyncio.get_running_loop().time() < deadline:
            try:
                resp = await client.post(
                    url,
                    json={},
                    headers={"Authorization": f"Bearer {token}"},
                    timeout=2.0,
                )
            except httpx.HTTPError as exc:
                last = type(exc).__name__
                await asyncio.sleep(0.3)
                continue
            # 已連上：後續 404/401 是設定錯誤，不再當暫時失敗重試。
            if resp.status_code == 404:
                raise RuntimeError(
                    f"MCP server 在 {url} 回 404——URL 路徑不對，"
                    "streamable HTTP 掛在 /mcp。"
                )
            if resp.status_code == 401:
                raise RuntimeError(f"MCP server 不認得設定裡的 token（{url}）。")
            break
        else:
            raise RuntimeError(f"MCP server 在 {timeout}s 內沒有就緒：{last}")

        unauth = await client.post(url, json={}, timeout=2.0)
        if unauth.status_code != 401:
            raise RuntimeError(
                f"MCP server 沒有擋下沒帶 token 的請求（收到 {unauth.status_code}）。"
            )


def _spawn_mcp(config_path: Path, verbose: bool) -> subprocess.Popen:
    # 子行程繼承父行程 stderr。
    cmd = [sys.executable, "-m", "telebrain.mcp", "--config", str(config_path)]
    if verbose:
        cmd.append("--verbose")
    return subprocess.Popen(cmd)


def _build_backends(config: Config) -> dict[str, AgentBackend]:
    return {
        name: AcpBackend(agent.command, agent.args, profile=get_profile(agent.profile))
        for name, agent in config.enabled_agents().items()
    }


class App:
    def __init__(self, config: Config, config_path: Path, verbose: bool = False) -> None:
        self._config = config
        self._config_path = config_path
        self._verbose = verbose
        self._group_id = str(config.chat.group_id)

        self._store = Store(config.database)
        self._chat: ChatAdapter = TelegramAdapter(
            config.chat.token,
            {
                chat_id: access.user_ids
                for chat_id, access in config.chat.allowed.items()
            },
            allowed_thread_ids_by_chat={
                chat_id: access.thread_ids
                for chat_id, access in config.chat.allowed.items()
                if access.thread_ids is not None
            },
        )
        self._backends = _build_backends(config)
        self._mcp_proc: subprocess.Popen | None = None
        self._brain: Brain | None = None
        self._executor: Executor | None = None
        self._scheduler: Scheduler | None = None
        self._approvals: Approvals | None = None
        # projects 的寫入走 projects.py，不經 Store。
        self._projects_con = projects.connect(config.database)

    async def run(self) -> None:
        try:
            await self._start()
            assert self._executor is not None and self._scheduler is not None
            assert self._approvals is not None
            # TaskGroup：任一任務失敗則整組取消。無 Executor 佇列——topic 平行處理。
            async with asyncio.TaskGroup() as tg:
                tg.create_task(self._listen(), name="chat")
                tg.create_task(self._scheduler.run_forever(), name="scheduler")
                tg.create_task(self._approvals.run_forever(), name="approvals")
        finally:
            await self._shutdown()

    # ------------------------------------------------------------------

    async def _start(self) -> None:
        log.info("啟動 MCP server 子行程 → %s", self._config.mcp.url)
        proc = _spawn_mcp(self._config_path, self._verbose)
        self._mcp_proc = proc
        await _wait_for_mcp(self._config.mcp.url, self._config.mcp.token)
        log.info("MCP server 就緒（pid %s）", proc.pid)

        mcp = McpServerRef(
            # 須與 server 端名稱一致；大腦權限白名單依此比對。
            name=MCP_SERVER_NAME,
            url=self._config.mcp.url,
            token=self._config.mcp.token,
        )
        notion_mcp = resolve_notion_reporter_ref(project=self._config.notion_reporter)

        await self._chat.start()
        # 啟動時確認 can_manage_topics，缺權限立即失敗。
        await self._chat.preflight(self._group_id)

        brain_agent = self._config.brain.agent
        registry = SessionRegistry()
        self._brain = Brain(
            backend=self._backends[brain_agent],
            chat=self._chat,
            store=self._store,
            config=self._config.brain,
            mcp=mcp,
            notion_mcp=notion_mcp,
            workdir=_brain_workdir(self._config.database),
            agent_catalog=self._config.agents,
            bypass_source=lambda: self._executor.bypass,
            registry=registry,
            agent_name=brain_agent,
            backends=self._backends,
        )
        if self._config.permissions.bypass_default:
            log.warning("⚠️ bypass 模式由 config.yaml 開機啟用；權限詢問全部自動放行")
        self._executor = Executor(
            store=self._store,
            chat=self._chat,
            backends=self._backends,
            group_id=self._group_id,
            self_repo=_detect_self_repo(),
            bypass_default=self._config.permissions.bypass_default,
            mcp=mcp,
            mcp_base_url=mcp_base_url(mcp.url),
            registry=registry,
        )
        self._scheduler = Scheduler(
            store=self._store,
            chat=self._chat,
            config=self._config.scheduler,
            backends=self._backends,
            agents=self._config.agents,
            self_repo=_detect_self_repo(),
            mcp=mcp,
        )
        self._approvals = Approvals(
            con=self._projects_con,
            store=self._store,
            chat=self._chat,
            group_id=self._group_id,
        )

        log.info(
            "大腦 %s（model=%s effort=%s）· 可派工 %s · 群組 %s",
            brain_agent,
            self._config.brain.model or "預設",
            self._config.brain.effort or "預設",
            sorted(self._config.enabled_agents()),
            self._group_id,
        )
        # 先啟動大腦再送開場訊息；設定錯誤時不打招呼。不在啟動時 resume 任何 session。
        await self._brain.start()
        log.info("大腦就緒")

        await self._chat.send(self._group_id, _hello(self._config))

    async def _listen(self) -> None:
        assert self._brain is not None
        async for msg in self._chat.listen():
            # 單則訊息失敗不中斷接收迴圈。
            try:
                await self._route(msg)
            except Exception as exc:  # noqa: BLE001
                log.exception("處理訊息失敗 chat=%s", msg.conversation_id)
                with contextlib.suppress(Exception):
                    await self._chat.send(
                        msg.conversation_id,
                        f"處理這則訊息時出錯：{exc!r}",
                        thread_id=msg.thread_id,
                    )

    async def _route(self, msg: IncomingMessage) -> None:
        assert self._brain is not None

        # 指令不進大腦。/reset、/bypass、/task 副作用不經 commands.run。
        if commands.looks_like_command(msg.text):
            if msg.sender_id != str(self._config.chat.admin_id):
                log.warning(
                    "丟棄來自 user %s 的指令：僅 admin %s 可下 slash 指令：%s",
                    msg.sender_id,
                    self._config.chat.admin_id,
                    (msg.text or "")[:80],
                )
                return
            log.info("指令：%s", msg.text)
            reset = commands.take_reset(msg.text)
            bypass = commands.take_bypass(msg.text)
            agent = commands.take_agent(
                msg.text, self._config.enabled_agents()
            )
            project_names = {
                r["name"]
                for r in self._store.list_enabled_project_candidates()
            }
            project_switch = commands.take_project_switch(
                msg.text, project_names
            )
            task = commands.take_task(
                msg.text, self._config.enabled_agents()
            )
            system = commands.take_system(msg.text)
            if reset == "do":
                reply = await self._brain.reload_session(
                    msg.conversation_id, msg.thread_id
                )
            elif reset == "usage":
                reply = commands.RESET_USAGE
            elif bypass in ("on", "off"):
                self._executor.set_bypass(bypass == "on")
                reply = f"bypass 已{'開啟' if bypass == 'on' else '關閉'}。"
            elif bypass == "usage":
                reply = commands.BYPASS_USAGE
            elif agent == "usage":
                reply = commands.agent_usage(self._config.enabled_agents())
            elif isinstance(agent, str):
                reply = await self._brain.switch_agent(
                    msg.conversation_id, msg.thread_id, agent
                )
            elif project_switch == "usage":
                reply = commands.project_switch_usage(project_names)
            elif isinstance(project_switch, str):
                reply = await self._brain.switch_project(
                    msg.conversation_id, msg.thread_id, project_switch
                )
            elif task == "usage":
                reply = commands.task_usage(self._config.enabled_agents())
            elif isinstance(task, commands.TaskCommand):
                reply = await self._open_task_topic(msg, task)
            elif system is not None:
                reply = await self._brain.set_system_prompt(
                    msg.conversation_id, msg.thread_id, system
                )
            else:
                reply = commands.run(self._projects_con, msg.text)
            await self._chat.send(
                msg.conversation_id, reply, thread_id=msg.thread_id
            )
            return

        if (
            msg.is_group
            and not msg.mentioned
            and self._config.chat.require_mention_for(int(msg.conversation_id))
        ):
            log.debug("靜默丟棄未 @ 機器人的群組訊息 chat=%s", msg.conversation_id)
            return

        if msg.thread_id:
            if await self._route_in_thread(msg):
                return

        await self._brain.handle(msg)

    async def _open_task_topic(
        self, msg: IncomingMessage, task: commands.TaskCommand
    ) -> str:
        """在下指令當下的 chat 開新 topic、登記 session，並自動執行原句。"""
        assert self._brain is not None
        project, title = await self._brain.extract_task(task.description)
        thread_id = await self._chat.open_thread(msg.conversation_id, title)
        await self._brain.open_thread_session(
            msg.conversation_id,
            thread_id,
            project=project,
            agent_name=task.agent,
        )
        log.info(
            "slash /task 開了 topic %s chat=%s project=%s agent=%s",
            thread_id,
            msg.conversation_id,
            project.name if project else None,
            task.agent,
        )
        # 原群組只回確認；執行結果出現在新 topic。
        asyncio.create_task(
            self._auto_run_task_topic(
                msg.conversation_id, thread_id, task.description
            )
        )
        agent_shown = task.agent
        if agent_shown is None:
            agent_shown = getattr(
                getattr(self._config, "brain", None), "agent", None
            ) or "default"
        return (
            f"已在目前群組開了新 topic（thread={thread_id}"
            f"，agent={agent_shown}）。"
            "後續請在那個 topic 裡繼續說。"
        )

    async def _auto_run_task_topic(
        self, chat_id: str, thread_id: str, description: str
    ) -> None:
        assert self._brain is not None
        try:
            await self._brain.run_in_thread(chat_id, thread_id, description)
        except Exception:  # noqa: BLE001
            log.exception(
                "/task 自動執行失敗 chat=%s thread=%s", chat_id, thread_id
            )

    async def _route_in_thread(self, msg: IncomingMessage) -> bool:
        """任務 topic 裡的訊息：餵給既有 session，不建 run。"""
        assert self._brain is not None
        assert msg.thread_id is not None
        chat_id = msg.conversation_id
        thread_id = msg.thread_id
        if not self._brain.knows_session(chat_id, thread_id):
            return False

        if self._brain.is_busy(chat_id, thread_id):
            await self._chat.send(
                chat_id,
                "還在跑，等它回報完再說。",
                thread_id=thread_id,
            )
            return True

        await self._brain.handle(msg)
        return True

    async def _shutdown(self) -> None:
        log.info("收工中…")
        # 逐步收尾；任一步失敗仍繼續（含終止 MCP 子行程）。
        if self._brain is not None:
            with contextlib.suppress(Exception):
                await self._brain.aclose()
        for backend in self._backends.values():
            with contextlib.suppress(Exception):
                await backend.aclose()
        with contextlib.suppress(Exception):
            await self._chat.stop()
        if self._mcp_proc is not None:
            self._mcp_proc.terminate()
            with contextlib.suppress(subprocess.TimeoutExpired):
                self._mcp_proc.wait(timeout=5)
            if self._mcp_proc.poll() is None:
                self._mcp_proc.kill()
        with contextlib.suppress(Exception):
            self._store.close()
        with contextlib.suppress(Exception):
            self._projects_con.close()


def _brain_workdir(database: Path) -> str:
    """大腦的 cwd：空目錄，不得指向任何 repo。"""
    workdir = Path(database).resolve().parent / ".brain"
    workdir.mkdir(parents=True, exist_ok=True)
    return str(workdir)


def _hello(config: Config) -> str:
    lines = [
        f"telebrain 起來了。大腦：{config.brain.agent}"
        + (f"（{config.brain.model}）" if config.brain.model else ""),
        f"可用 agent：{', '.join(sorted(config.enabled_agents())) or '（沒有）'}",
    ]
    if config.permissions.bypass_default:
        lines.append(
            "⚠️ Bypass 模式由 config.yaml 開機啟用中。用 /bypass off 關閉。"
        )
    return "\n".join(lines)


DEFAULT_CONFIG = Path("config.yaml")


def _build_parser() -> argparse.ArgumentParser:
    # default=SUPPRESS：子解析器複製 namespace 時不覆寫父層已解析的 --config。
    common = argparse.ArgumentParser(add_help=False)
    common.add_argument(
        "--config", type=Path, default=argparse.SUPPRESS,
        help=f"設定檔路徑（預設 {DEFAULT_CONFIG}）",
    )
    common.add_argument(
        "-v", "--verbose", action="store_true", default=argparse.SUPPRESS,
        help="輸出 DEBUG 等級的日誌",
    )

    parser = argparse.ArgumentParser(prog="telebrain", parents=[common])
    sub = parser.add_subparsers(dest="command")

    project = sub.add_parser("project", help="管理 agent 碰得到的專案")
    actions = project.add_subparsers(dest="action", required=True)

    add = actions.add_parser("add", parents=[common], help="註冊一個專案")
    add.add_argument("name", help="之後在對話裡叫它的名字")
    add.add_argument("path")
    add.add_argument(
        "--writable",
        action="store_true",
        help="允許改檔與執行任意指令。省略則為唯讀。",
    )
    add.add_argument("--description", default="")

    actions.add_parser("list", parents=[common], help="列出已註冊的專案")

    writable = actions.add_parser("writable", parents=[common], help="切換可寫")
    writable.add_argument("name")
    writable.add_argument("value", choices=["on", "off"])

    remove = actions.add_parser("remove", parents=[common], help="移除專案")
    remove.add_argument("name")

    return parser


def _run_project_command(args: argparse.Namespace, config_path: Path) -> None:
    config = load(config_path)
    con = projects.connect(config.database)
    try:
        if args.action == "add":
            print(
                projects.add(
                    con,
                    name=args.name,
                    path=args.path,
                    writable=args.writable,
                    description=args.description,
                )
            )
        elif args.action == "list":
            print(projects.listing(con))
        elif args.action == "writable":
            print(projects.set_writable(con, args.name, args.value == "on"))
        elif args.action == "remove":
            print(projects.remove(con, args.name))
    finally:
        con.close()


def main(argv: list[str] | None = None) -> None:
    args = _build_parser().parse_args(argv)
    config_path = getattr(args, "config", DEFAULT_CONFIG)
    logs.setup(getattr(args, "verbose", False))

    if args.command == "project":
        try:
            _run_project_command(args, config_path)
        except projects.ProjectError as exc:
            raise SystemExit(str(exc)) from exc
        return

    config = load(config_path)
    app = App(config, config_path.resolve(), verbose=getattr(args, "verbose", False))
    try:
        asyncio.run(app.run())
    except KeyboardInterrupt:
        print("收到中斷，收工。")


if __name__ == "__main__":
    main()

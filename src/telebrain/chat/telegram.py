"""Telegram 的 ChatAdapter 實作（D22：supergroup + Topics）。

要求 bot 是該 supergroup 的管理員、有 can_manage_topics 權限，且群組開啟 Topics。
"""

from __future__ import annotations

import asyncio
import logging
import uuid
from typing import AsyncIterator, Collection, Mapping, Sequence

from telegram import InlineKeyboardButton, InlineKeyboardMarkup, Update
from telegram.constants import ParseMode
from telegram.ext import (
    ApplicationBuilder,
    CallbackQueryHandler,
    ContextTypes,
    MessageHandler,
    filters,
)

from .base import Choice, IncomingMessage, MessageFormat

TELEGRAM_MESSAGE_LIMIT = 4096

log = logging.getLogger(__name__)

_PARSE_MODE: dict[MessageFormat, ParseMode | None] = {
    "plain": None,
    "markdown": ParseMode.MARKDOWN_V2,
    "html": ParseMode.HTML,
}


def is_mentioned(mentions: Sequence[str], bot_username: str | None) -> bool:
    """`mentions` 是訊息裡所有 @xxx 提及字串（含 @）；比對是否含機器人自己。"""
    if not bot_username:
        return False
    target = f"@{bot_username}".lower()
    return any(m.lower() == target for m in mentions)


def strip_leading_mention(text: str, bot_username: str | None) -> str:
    """去掉開頭的 @BotName（含其後空白），讓後面接的 /指令能被 looks_like_command 認出。

    使用者常見輸入順序是「@BotName /task ...」；不剝除的話整則文字被當成
    一般對話（開頭不是 `/`），指令永遠解析不到。
    """
    if not bot_username:
        return text
    stripped = text.lstrip()
    prefix = f"@{bot_username}"
    if stripped[: len(prefix)].lower() == prefix.lower():
        return stripped[len(prefix):].lstrip()
    return text


def incoming_thread_id(message_thread_id: int | None) -> str | None:
    """Telegram message_thread_id → sessions key。

    Forum General 常省略此欄，或送 message_thread_id=1；兩者皆對應 None。
    對 General 送 message_thread_id=1 會 BadRequest: Message thread not found。
    """
    if message_thread_id is None or message_thread_id == 1:
        return None
    return str(message_thread_id)


def api_message_thread_id(thread_id: str | None) -> int | None:
    """送 Telegram API 用的 message_thread_id；General（None / '1'）一律省略。"""
    if thread_id is None or thread_id == "1":
        return None
    return int(thread_id)


def is_thread_allowed(
    internal_thread_id: str | None,
    allowed_thread_ids: Collection[int | None] | None,
) -> bool:
    """內部 thread_id 是否落在允許集合；allowed_thread_ids 為 None 表示不限制。"""
    if allowed_thread_ids is None:
        return True
    if internal_thread_id is None:
        return None in allowed_thread_ids
    try:
        return int(internal_thread_id) in allowed_thread_ids
    except ValueError:
        return False


def check_forum_rights(chat, member, conversation_id: str) -> None:
    """驗證 bot 開得了 topic。分開成純函式，測試不用碰 Telegram 物件。"""
    if not getattr(chat, "is_forum", False):
        raise RuntimeError(
            f"群組 {conversation_id} 沒有開啟 Topics。"
            "群組設定裡把「話題（Topics）」打開——任務要靠它分開。"
        )
    status = str(getattr(member, "status", ""))
    if status != "administrator":
        raise RuntimeError(
            f"bot 在群組 {conversation_id} 裡不是管理員（目前是 {status!r}）。"
            "把它設成管理員並勾選「管理話題」。"
        )
    if not getattr(member, "can_manage_topics", False):
        raise RuntimeError(
            f"bot 在群組 {conversation_id} 裡沒有「管理話題（Manage Topics）」權限，"
            "開不了任務 topic。到群組設定 → 管理員 → 選擇 bot → 打開那個開關。"
        )


class TelegramAdapter:
    max_message_length = TELEGRAM_MESSAGE_LIMIT

    def __init__(
        self,
        token: str,
        allowed_users_by_chat: Mapping[int, Sequence[int]],
        *,
        allowed_thread_ids_by_chat: (
            Mapping[int, Sequence[int | None]] | None
        ) = None,
    ) -> None:
        self._allowed_users_by_chat = {
            chat_id: set(users) for chat_id, users in allowed_users_by_chat.items()
        }
        # chat 不在此 map → 不限 thread；值為允許的內部表示（null = General）。
        self._allowed_thread_ids_by_chat: dict[int, frozenset[int | None]] = {
            chat_id: frozenset(threads)
            for chat_id, threads in (allowed_thread_ids_by_chat or {}).items()
        }
        self._app = ApplicationBuilder().token(token).build()
        self._bot_username: str | None = None
        self._inbox: asyncio.Queue[IncomingMessage] = asyncio.Queue()
        # ask() 等待中的 Future；key 為問題 id。
        self._pending: dict[str, asyncio.Future[str]] = {}

        # 包含 COMMAND（/ 開頭由 telebrain 解析，不進大腦）。
        self._app.add_handler(MessageHandler(filters.TEXT, self._on_message))
        self._app.add_handler(CallbackQueryHandler(self._on_callback))

    # ---- 生命週期 ----

    async def start(self) -> None:
        await self._app.initialize()
        me = await self._app.bot.get_me()
        self._bot_username = me.username
        await self._app.start()
        updater = self._app.updater
        if updater is None:
            raise RuntimeError("Application 沒有 updater，無法輪詢")
        await updater.start_polling()
        log.info(
            "Telegram 開始輪詢，白名單 chat=%s",
            sorted(self._allowed_users_by_chat),
        )

    async def preflight(self, conversation_id: str) -> None:
        chat = await self._app.bot.get_chat(int(conversation_id))
        me = await self._app.bot.get_me()
        member = await self._app.bot.get_chat_member(int(conversation_id), me.id)
        check_forum_rights(chat, member, conversation_id)
        log.info("群組 %s 檢查通過，開得了 topic", conversation_id)

    async def stop(self) -> None:
        updater = self._app.updater
        if updater is not None:
            await updater.stop()
        await self._app.stop()
        await self._app.shutdown()
        log.info("Telegram 已斷線")

    # ---- 收 ----

    async def _on_message(self, update: Update, _ctx: ContextTypes.DEFAULT_TYPE) -> None:
        msg = update.effective_message
        chat = update.effective_chat
        if msg is None or chat is None:
            return
        # D9：不在白名單則靜默丟棄（僅本機 log）。
        allowed_users = self._allowed_users_by_chat.get(chat.id)
        if allowed_users is None:
            log.warning(
                "丟棄來自 chat %s 的訊息：不在白名單 %s 裡",
                chat.id,
                sorted(self._allowed_users_by_chat),
            )
            return

        # 另驗 sender；from_user 為 None（頻道貼文、匿名管理員）視為不認得。
        sender = msg.from_user.id if msg.from_user else None
        if sender not in allowed_users:
            log.warning(
                "丟棄來自 user %s（chat %s）的訊息：不在該 chat 的白名單 %s 裡",
                sender,
                chat.id,
                sorted(allowed_users),
            )
            return

        thread_id = incoming_thread_id(msg.message_thread_id)
        allowed_threads = self._allowed_thread_ids_by_chat.get(chat.id)
        if not is_thread_allowed(thread_id, allowed_threads):
            log.warning(
                "丟棄來自 chat %s user %s thread %s 的訊息：不在允許 thread 清單 %s 裡",
                chat.id,
                sender,
                thread_id,
                sorted(
                    allowed_threads,
                    key=lambda t: (t is not None, t if t is not None else 0),
                ),
            )
            return

        log.debug(
            "收到訊息 chat=%s thread=%s：%s",
            chat.id,
            msg.message_thread_id,
            (msg.text or "")[:80],
        )
        mentions = list(msg.parse_entities(["mention"]).values())
        text = strip_leading_mention(msg.text or "", self._bot_username)
        await self._inbox.put(
            IncomingMessage(
                conversation_id=str(chat.id),
                message_id=str(msg.message_id),
                sender_id=str(msg.from_user.id) if msg.from_user else "",
                text=text,
                thread_id=thread_id,
                reply_to_message_id=(
                    str(msg.reply_to_message.message_id) if msg.reply_to_message else None
                ),
                mentioned=is_mentioned(mentions, self._bot_username),
                is_group=chat.type != "private",
            )
        )

    async def listen(self) -> AsyncIterator[IncomingMessage]:
        while True:
            yield await self._inbox.get()

    # ---- 送 ----

    async def send(
        self,
        conversation_id: str,
        text: str,
        *,
        thread_id: str | None = None,
        reply_to_message_id: str | None = None,
        format: MessageFormat = "plain",
    ) -> str:
        kwargs: dict = {
            "chat_id": int(conversation_id),
            "text": text,
            "message_thread_id": api_message_thread_id(thread_id),
            "reply_to_message_id": (
                int(reply_to_message_id) if reply_to_message_id else None
            ),
        }
        parse_mode = _PARSE_MODE[format]
        if parse_mode is not None:
            kwargs["parse_mode"] = parse_mode
        msg = await self._app.bot.send_message(**kwargs)
        return str(msg.message_id)

    async def edit(
        self,
        conversation_id: str,
        message_id: str,
        text: str,
        *,
        format: MessageFormat = "plain",
    ) -> None:
        kwargs: dict = {
            "chat_id": int(conversation_id),
            "message_id": int(message_id),
            "text": text,
        }
        parse_mode = _PARSE_MODE[format]
        if parse_mode is not None:
            kwargs["parse_mode"] = parse_mode
        await self._app.bot.edit_message_text(**kwargs)

    # ---- thread / topic ----

    async def open_thread(self, conversation_id: str, title: str) -> str:
        topic = await self._app.bot.create_forum_topic(
            chat_id=int(conversation_id), name=title[:128]
        )
        return str(topic.message_thread_id)

    async def close_thread(self, conversation_id: str, thread_id: str) -> None:
        await self._app.bot.close_forum_topic(
            chat_id=int(conversation_id), message_thread_id=int(thread_id)
        )

    # ---- 問 ----

    async def ask(
        self,
        conversation_id: str,
        question: str,
        choices: Sequence[Choice],
        *,
        thread_id: str | None = None,
        timeout_seconds: float = 900.0,
    ) -> str | None:
        ask_id = uuid.uuid4().hex[:12]
        keyboard = InlineKeyboardMarkup(
            [[InlineKeyboardButton(c.label, callback_data=f"{ask_id}:{c.id}")] for c in choices]
        )
        await self._app.bot.send_message(
            chat_id=int(conversation_id),
            text=question,
            message_thread_id=api_message_thread_id(thread_id),
            reply_markup=keyboard,
        )

        future: asyncio.Future[str] = asyncio.get_running_loop().create_future()
        self._pending[ask_id] = future
        try:
            return await asyncio.wait_for(future, timeout=timeout_seconds)
        except asyncio.TimeoutError:
            return None
        finally:
            self._pending.pop(ask_id, None)

    async def _on_callback(self, update: Update, _ctx: ContextTypes.DEFAULT_TYPE) -> None:
        query = update.callback_query
        if query is None or not query.data:
            return
        await query.answer()
        ask_id, _, choice_id = query.data.partition(":")
        future = self._pending.get(ask_id)
        if future is not None and not future.done():
            future.set_result(choice_id)

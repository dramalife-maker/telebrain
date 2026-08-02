"""專案註冊。

註冊專案等於授予檔案存取權，所以這裡的驗證要嚴：路徑打錯、名字重複、
不小心開了可寫，都要在指令當下就看得出來。
"""

import pytest

from telebrain import projects
from telebrain.projects import ProjectError


@pytest.fixture
def con(tmp_path):
    c = projects.connect(tmp_path / "t.db")
    yield c
    c.close()


@pytest.fixture
def repo(tmp_path):
    d = tmp_path / "repo"
    d.mkdir()
    return d


class TestAdd:
    def test_預設是唯讀(self, con, repo):
        out = projects.add(con, name="web", path=str(repo))
        assert "唯讀" in out
        row = con.execute("SELECT * FROM projects").fetchone()
        assert row["writable"] == 0

    def test_可寫要顯式指定(self, con, repo):
        projects.add(con, name="web", path=str(repo), writable=True)
        assert con.execute("SELECT writable FROM projects").fetchone()[0] == 1

    def test_路徑存成絕對路徑(self, con, repo):
        """executor 是拿它跟 agent 的 cwd 比對的，相對路徑會比不出來。"""
        projects.add(con, name="web", path=str(repo))
        assert con.execute("SELECT path FROM projects").fetchone()[0] == str(
            repo.resolve()
        )

    def test_路徑不存在就擋下(self, con, tmp_path):
        """註冊得起來的話每次派工都會怪怪地失敗，而且看不出是路徑打錯。"""
        with pytest.raises(ProjectError, match="不是一個存在的目錄"):
            projects.add(con, name="web", path=str(tmp_path / "nope"))

    def test_指向檔案而不是目錄也擋下(self, con, tmp_path):
        f = tmp_path / "a.txt"
        f.write_text("x", encoding="utf-8")
        with pytest.raises(ProjectError):
            projects.add(con, name="web", path=str(f))

    def test_名字重複會擋下(self, con, repo):
        projects.add(con, name="web", path=str(repo))
        with pytest.raises(ProjectError, match="已經有一個"):
            projects.add(con, name="web", path=str(repo))

    def test_失敗時不留下半筆資料(self, con, tmp_path):
        with pytest.raises(ProjectError):
            projects.add(con, name="web", path=str(tmp_path / "nope"))
        assert con.execute("SELECT count(*) FROM projects").fetchone()[0] == 0

    def test_空名字擋下(self, con, repo):
        with pytest.raises(ProjectError):
            projects.add(con, name="   ", path=str(repo))


class TestWritable:
    def test_開關都能切(self, con, repo):
        projects.add(con, name="web", path=str(repo))
        projects.set_writable(con, "web", True)
        assert con.execute("SELECT writable FROM projects").fetchone()[0] == 1
        projects.set_writable(con, "web", False)
        assert con.execute("SELECT writable FROM projects").fetchone()[0] == 0

    def test_開啟時要講清楚給了什麼權限(self, con, repo):
        projects.add(con, name="web", path=str(repo))
        out = projects.set_writable(con, "web", True)
        assert "改檔" in out and "指令" in out

    def test_名字不分大小寫(self, con, repo):
        projects.add(con, name="Web", path=str(repo))
        projects.set_writable(con, "wEB", True)
        assert con.execute("SELECT writable FROM projects").fetchone()[0] == 1

    def test_找不到就報錯(self, con):
        with pytest.raises(ProjectError, match="找不到"):
            projects.set_writable(con, "nope", True)


class TestRemove:
    def test_移除後就查不到(self, con, repo):
        projects.add(con, name="web", path=str(repo))
        projects.remove(con, "web")
        assert con.execute("SELECT count(*) FROM projects").fetchone()[0] == 0

    def test_找不到就報錯(self, con):
        with pytest.raises(ProjectError, match="找不到"):
            projects.remove(con, "nope")


class TestListing:
    def test_空的時候講人話(self, con):
        assert "還沒有" in projects.listing(con)

    def test_標示可寫與唯讀(self, con, repo, tmp_path):
        other = tmp_path / "docs"
        other.mkdir()
        projects.add(con, name="web", path=str(repo), writable=True)
        projects.add(con, name="docs", path=str(other), description="文件")
        out = projects.listing(con)
        assert "可寫" in out and "唯讀" in out and "文件" in out


class TestCli:
    """指令列的接線：--config 兩種位置都要能用。"""

    @pytest.fixture
    def config_file(self, tmp_path):
        path = tmp_path / "config.yaml"
        path.write_text(
            "database: "
            + str(tmp_path / "t.db").replace("\\", "/")
            + "\n"
            "chat: {token: x, allowed_chat_ids: [-100],"
            " allowed_user_ids: [42], group_id: -100}\n"
            "mcp: {token: y}\n"
            "brain: {agent: claude-code}\n"
            "agents: {claude-code: {command: claude-agent-acp}}\n",
            encoding="utf-8",
        )
        return path

    def test_config_放在子命令後面(self, config_file, repo, capsys):
        from telebrain.__main__ import main

        main(["project", "add", "web", str(repo), "--config", str(config_file)])
        assert "已註冊 web" in capsys.readouterr().out

    def test_config_放在子命令前面(self, config_file, repo, capsys):
        """argparse 的子解析器會覆寫 namespace，這個位置最容易壞。"""
        from telebrain.__main__ import main

        main(["--config", str(config_file), "project", "add", "web", str(repo)])
        main(["--config", str(config_file), "project", "list"])
        out = capsys.readouterr().out
        assert "已註冊 web" in out
        assert "唯讀" in out

    def test_錯誤會讓指令以非零結束(self, config_file, tmp_path):
        from telebrain.__main__ import main

        with pytest.raises(SystemExit):
            main(
                [
                    "project",
                    "add",
                    "web",
                    str(tmp_path / "nope"),
                    "--config",
                    str(config_file),
                ]
            )

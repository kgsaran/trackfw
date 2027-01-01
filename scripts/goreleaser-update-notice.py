#!/usr/bin/env python3
"""goreleaser-update-notice: abre uma issue quando ha GoReleaser mais novo que o fixado.

Executado pelo workflow .github/workflows/goreleaser-update-notice.yml (issue #724).
A versao fixada vem do .tool-versions. Uma release conta quando e estavel
(nem draft nem pre-release, tag vX.Y.Z) e foi publicada ha 7 dias ou mais.
A issue leva um marcador no corpo; so issues do github-actions[bot] deduplicam,
porque o repositorio e publico. Qualquer duvida sobre os dados sai com rc=1.

Uso:
  goreleaser-update-notice.py              consulta e, se preciso, cria a issue
  goreleaser-update-notice.py --dry-run    consulta e imprime, sem criar
  goreleaser-update-notice.py --self-test  sem rede

Autenticacao: a do `gh` (no CI, GH_TOKEN). So biblioteca padrao.
"""
import argparse
import contextlib
import io
import json
import os
import re
import subprocess
import sys
import tempfile
from datetime import datetime, timedelta, timezone
from pathlib import Path

UPSTREAM = "goreleaser/goreleaser"
DEFAULT_REPOSITORY = "kgsaran/trackfw"
BOT = "github-actions[bot]"
LABEL = "dependencies"
MIN_AGE = timedelta(days=7)
PINNED_LINE = re.compile(r"goreleaser ([0-9]+\.[0-9]+\.[0-9]+)")
STABLE_TAG = re.compile(r"v([0-9]+)\.([0-9]+)\.([0-9]+)")
REPOSITORY = re.compile(r"[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+")
DEFAULT_TOOL_VERSIONS = Path(__file__).resolve().parent.parent / ".tool-versions"


class CheckError(Exception):
    """Dado ou consulta em que nao se pode confiar: o aviso fica vermelho."""


def read_pinned(path):
    """Mesma regra de checkToolVersions (internal/generators/goreleaser_pin_test.go)."""
    try:
        data = Path(path).read_bytes()
    except OSError as exc:
        raise CheckError(f"nao foi possivel ler {path}: {exc.strerror}") from exc
    data = data.replace(b"\r\n", b"\n")
    if any(b not in (9, 10) and not 0x20 <= b <= 0x7E for b in data):
        raise CheckError(f"{path}: byte fora de ASCII imprimivel, tab ou quebra de linha")
    lines = []
    for raw in data.decode("ascii").split("\n"):
        line = raw.split("#", 1)[0].strip()
        if line.split()[:1] == ["goreleaser"]:
            lines.append(line)
    if len(lines) != 1:
        raise CheckError(f"{path}: esperada uma linha goreleaser, encontradas {len(lines)}")
    match = PINNED_LINE.fullmatch(lines[0])
    if not match:
        raise CheckError(f"{path}: a linha nao e 'goreleaser X.Y.Z'")
    return match.group(1)


def version_key(text):
    return tuple(int(part) for part in text.split("."))


def stable_releases(releases):
    """Mapa 'X.Y.Z' -> published_at das releases estaveis."""
    if not releases:
        raise CheckError("lista de releases vazia")
    stable = {}
    for item in releases:
        if not (
            isinstance(item, dict)
            and isinstance(item.get("tag_name"), str)
            and isinstance(item.get("draft"), bool)
            and isinstance(item.get("prerelease"), bool)
        ):
            raise CheckError("release com JSON inesperado")
        if item["draft"] or item["prerelease"] or not STABLE_TAG.fullmatch(item["tag_name"]):
            continue
        try:
            published = datetime.strptime(item.get("published_at"), "%Y-%m-%dT%H:%M:%SZ")
        except (TypeError, ValueError) as exc:
            raise CheckError("release estavel sem published_at valido") from exc
        stable[item["tag_name"][1:]] = published.replace(tzinfo=timezone.utc)
    return stable


def marker(version):
    return f"<!-- goreleaser-update: v{version} -->"


def already_notified(version, issues):
    found = False
    for item in issues:
        if not isinstance(item, dict):
            raise CheckError("issue com JSON inesperado")
        if "pull_request" in item:
            continue
        user, body = item.get("user"), item.get("body")
        if not isinstance(user, (dict, type(None))) or not isinstance(body, (str, type(None))):
            raise CheckError("issue com JSON inesperado")
        if user is None or user.get("login") != BOT:
            continue
        found = found or marker(version) in (body or "")
    return found


def decide(pinned, releases, issues, now):
    """Funcao pura: (avisar, motivo, versao, publicada_em)."""
    stable = stable_releases(releases)
    if pinned not in stable:
        raise CheckError(f"versao fixada v{pinned} ausente da lista de releases estaveis")
    newer = [v for v in stable if version_key(v) > version_key(pinned) and now - stable[v] >= MIN_AGE]
    if not newer:
        return False, f"nenhuma versao estavel acima de v{pinned} com 7 dias ou mais", None, None
    version = max(newer, key=version_key)
    if already_notified(version, issues):
        return False, f"v{version} ja tem issue do {BOT}", version, stable[version]
    return True, f"v{version} e mais nova que v{pinned}", version, stable[version]


def render_issue(pinned, version, published):
    major = version_key(version)[0] > version_key(pinned)[0]
    title = f"GoReleaser v{version} disponível (fixado: v{pinned})"
    warning = ""
    if major:
        title = f"GoReleaser v{version} disponível: versão major nova (fixado: v{pinned})"
        warning = (
            "> **Atenção: versão major nova.** Pode haver mudança incompatível "
            "na linha de comando ou na configuração.\n\n"
        )
    body = (
        f"{marker(version)}\n\n"
        f"{warning}"
        "Há uma versão estável do GoReleaser mais nova que a fixada.\n\n"
        f"- Versão fixada: v{pinned}\n"
        f"- Versão nova: v{version}, publicada em {published:%Y-%m-%d}\n"
        f"- Release: https://github.com/{UPSTREAM}/releases/tag/v{version}\n\n"
        "**O que fazer:** confirme que a release ainda existe, leia as notas e abra um PR "
        "que altere só o `.tool-versions`. O release simulado (job `goreleaser-snapshot`) "
        "testa a versão nova.\n"
    )
    return {"title": title, "body": body, "labels": [LABEL]}


def run_gh(args, stdin=None):
    try:
        done = subprocess.run(
            ["gh", *args], input=stdin, capture_output=True, encoding="utf-8", timeout=120
        )
    except (OSError, subprocess.SubprocessError, UnicodeError) as exc:
        return 1, "", type(exc).__name__
    return done.returncode, done.stdout, done.stderr


def gh_json(runner, args, what, stdin=None):
    rc, out, err = runner(args, stdin)
    if rc != 0:
        raise CheckError(f"{what} falhou (gh rc={rc}): {' '.join(err.split())[:300]}")
    try:
        return json.loads(out)
    except ValueError as exc:
        raise CheckError(f"{what}: resposta nao e JSON") from exc


def gh_list(runner, path, what):
    """Todas as paginas. O gh segue o cabecalho Link e sai != 0 se uma pagina falhar."""
    pages = gh_json(runner, ["api", "--paginate", "--slurp", path], what)
    if not isinstance(pages, list) or not all(isinstance(page, list) for page in pages):
        raise CheckError(f"{what}: JSON inesperado")
    return [item for page in pages for item in page]


def notify(tool_versions, repository, dry_run, runner, now):
    if not REPOSITORY.fullmatch(repository):
        raise CheckError("GITHUB_REPOSITORY fora da forma dono/nome")
    pinned = read_pinned(tool_versions)
    releases = gh_list(runner, f"repos/{UPSTREAM}/releases?per_page=100", "listar releases")
    issues = gh_list(runner, f"repos/{repository}/issues?state=all&per_page=100", "listar issues")
    warn, reason, version, published = decide(pinned, releases, issues, now)
    if not warn:
        print(f"Nada a avisar: {reason}.")
        return
    issue = render_issue(pinned, version, published)
    if dry_run:
        print(f"dry-run: abriria em {repository}, label {LABEL}\n")
        print(f"Título: {issue['title']}\n\n{issue['body']}", end="")
        return
    created = gh_json(
        runner,
        ["api", "--method", "POST", f"repos/{repository}/issues", "--input", "-"],
        "criar issue",
        json.dumps(issue),
    )
    if not isinstance(created, dict) or not isinstance(created.get("number"), int):
        raise CheckError("criar issue: JSON inesperado")
    print(f"Issue #{created['number']} criada: {reason}.")


def main(argv=None, runner=run_gh, now=None):
    parser = argparse.ArgumentParser(description="Aviso de versao nova do GoReleaser.")
    parser.add_argument("--dry-run", action="store_true")
    parser.add_argument("--self-test", action="store_true")
    parser.add_argument("--tool-versions", default=DEFAULT_TOOL_VERSIONS)
    args = parser.parse_args(argv)
    if args.self_test:
        return self_test()
    try:
        notify(
            args.tool_versions,
            os.environ.get("GITHUB_REPOSITORY") or DEFAULT_REPOSITORY,
            args.dry_run,
            runner,
            now or datetime.now(timezone.utc),
        )
    except CheckError as exc:
        print(f"ERRO: {exc}", file=sys.stderr)
        return 1
    return 0


# --- autoteste (sem rede) ----------------------------------------------------

NOW = datetime(2027, 1, 1, 12, 0, 0, tzinfo=timezone.utc)


def _release(tag, days=30, draft=False, prerelease=False):
    published = (NOW - timedelta(days=days)).strftime("%Y-%m-%dT%H:%M:%SZ")
    return {"tag_name": tag, "draft": draft, "prerelease": prerelease, "published_at": published}


def _issue(version, login=BOT, **extra):
    return {"user": {"login": login}, "body": f"{marker(version)}\n\ntexto", **extra}


def _fake_gh(releases, issues=(), fail=None, post_out='{"number": 7}'):
    """runner falso. releases/issues: lista de itens (uma pagina) ou str (stdout cru)."""
    calls = []

    def runner(args, stdin=None):
        kind = "post" if "POST" in args else "releases" if "/releases" in args[-1] else "issues"
        calls.append((kind, args, stdin))
        if kind == fail:
            return 1, "[[", "HTTP 500: Internal Server Error\n::error::nao emitir"
        if kind == "post":
            return 0, post_out, ""
        data = releases if kind == "releases" else issues
        return 0, data if isinstance(data, str) else json.dumps([list(data)]), ""

    return runner, calls


def self_test():
    base = _release("v2.20.6", days=22)
    new = _release("v2.20.7", days=8)

    def ask(releases, issues=(), pinned="2.20.6"):
        return decide(pinned, releases, list(issues), NOW)

    def warns(releases, issues=(), pinned="2.20.6"):
        warn, _, version, _ = ask(releases, issues, pinned)
        return version if warn else None

    def refused(fn):
        try:
            fn()
        except CheckError:
            return True
        return False

    def run(releases, issues=(), fail=None, post_out='{"number": 7}', flags=(), pin=b"goreleaser 2.20.6\n"):
        runner, calls = _fake_gh(releases, issues, fail, post_out)
        out, err = io.StringIO(), io.StringIO()
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / ".tool-versions"
            if pin is not None:
                path.write_bytes(pin)
            with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
                rc = main(["--tool-versions", str(path), *flags], runner=runner, now=NOW)
        posts = [json.loads(stdin) for kind, _, stdin in calls if kind == "post"]
        return rc, posts, out.getvalue(), err.getvalue(), calls

    def red(*args, **kwargs):
        rc, posts, _, err, _ = run(*args, **kwargs)
        no_command = not any(line.startswith("::") for line in err.splitlines())
        return rc == 1 and err.startswith("ERRO: ") and no_command and (
            not posts or kwargs.get("fail") == "post" or "post_out" in kwargs
        )

    def pinned_of(data):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / ".tool-versions"
            path.write_bytes(data)
            return read_pinned(path)

    def full_run():
        rc, posts, _, _, calls = run([base, new])
        listed = [a for kind, a, _ in calls if kind != "post"]
        return (
            rc == 0
            and len(posts) == 1
            and posts[0] == render_issue("2.20.6", "2.20.7", NOW - timedelta(days=8))
            and marker("2.20.7") in posts[0]["body"]
            and posts[0]["labels"] == [LABEL]
            and all("--paginate" in a and "--slurp" in a for a in listed)
            and "state=all" in listed[1][-1]
        )

    def second_page():
        pages = json.dumps([[_release("v2.20.7", days=8)], [base]])
        rc, posts, _, _, _ = run(pages)
        return rc == 0 and len(posts) == 1

    def dry():
        rc, posts, out, _, _ = run([base, new], flags=["--dry-run"])
        return rc == 0 and not posts and "Título: GoReleaser v2.20.7" in out

    def quiet():
        rc, posts, out, _, _ = run([base])
        return rc == 0 and not posts and out.startswith("Nada a avisar")

    def major():
        issue = render_issue("2.20.6", "3.0.0", NOW)
        minor = render_issue("2.20.6", "2.21.0", NOW)
        return "major" in issue["title"] and "major" in issue["body"] and "major" not in minor["title"] + minor["body"]

    bad_tags = ["v2.21.0;$(id)", "v2.21.0\n", "v２.21.0", "2.21.0", "v2.21.0-abc-nightly", "v2.21"]
    no_date = dict(new, published_at=None)

    cases = [
        ("avisa-8-dias", "uma versao estavel publicada ha 8 dias e anunciada",
         lambda: warns([base, new]) == "2.20.7"),
        ("avisa-7-dias", "7 dias exatos ja contam",
         lambda: warns([base, _release("v2.20.7", days=7)]) == "2.20.7"),
        ("nao-avisa-6-dias", "uma versao com 6 dias ainda nao e anunciada",
         lambda: warns([base, _release("v2.20.7", days=6)]) is None),
        ("recente-nao-esconde", "a versao recente nao esconde a anterior ja elegivel",
         lambda: warns([_release("v2.20.8", days=1), new, base]) == "2.20.7"),
        ("numerica-nao-avisa", "2.9.0 nao e mais nova que 2.20.6",
         lambda: warns([base, _release("v2.9.0")]) is None),
        ("numerica-avisa", "2.20.0 e mais nova que 2.9.0",
         lambda: warns([_release("v2.9.0"), _release("v2.20.0")], pinned="2.9.0") == "2.20.0"),
        ("numerica-maior", "entre 2.20.9 e 2.20.10 anuncia a 2.20.10",
         lambda: warns([base, _release("v2.20.9"), _release("v2.20.10")]) == "2.20.10"),
        ("nightly-prerelease-draft", "pre-release, nightly e draft nao contam",
         lambda: warns([base, _release("v2.21.0", prerelease=True), _release("v2.22.0", draft=True),
                        _release("v2.23.0-abc-nightly")]) is None),
        ("tag-invalida", "tag fora de vX.Y.Z (injecao, quebra de linha, digito nao ASCII) e ignorada",
         lambda: all(warns([base, _release(tag)]) is None for tag in bad_tags)),
        ("bot-suprime", "a issue do bot com o marcador, mesmo fechada, impede outra",
         lambda: warns([base, new], [_issue("2.20.7", state="closed")]) is None),
        ("terceiro-nao-suprime", "issue de terceiro com o mesmo marcador nao cala o aviso",
         lambda: warns([base, new], [_issue("2.20.7", login="alguem"), dict(_issue("2.20.7"), user=None)]) == "2.20.7"),
        ("pr-nao-suprime", "um PR do bot com o marcador nao conta como aviso",
         lambda: warns([base, new], [_issue("2.20.7", pull_request={})]) == "2.20.7"),
        ("outra-versao-nao-suprime", "o aviso de uma versao anterior nao cala o da seguinte",
         lambda: warns([base, new], [_issue("2.20.70"), _issue("2.20.6"), dict(_issue("2.20.7"), body=None)]) == "2.20.7"),
        ("major", "versao major nova sai destacada e a minor nao", major),
        ("cria-issue", "a execucao normal pagina as duas listas e cria uma issue com marcador e label", full_run),
        ("fixada-pagina-2", "a fixada na segunda pagina e encontrada", second_page),
        ("dry-run", "--dry-run mostra a issue e nao cria", dry),
        ("nada-a-avisar", "sem versao nova sai 0 e nao cria", quiet),
        ("api-500-releases", "consulta de releases com rc diferente de 0 reprova",
         lambda: red([base, new], fail="releases")),
        ("pagina-malformada", "segunda pagina malformada com rc=0 reprova sem criar a issue da primeira",
         lambda: all(red(first + rest) for first in [json.dumps([[base, new]])[:-1]]
                     for rest in (", {}]", ", ]", ', [{"tag_name":]'))),
        ("api-500-issues", "erro na consulta de issues reprova sem criar",
         lambda: red([base, new], fail="issues")),
        ("api-500-criar", "erro ao criar a issue reprova", lambda: red([base, new], fail="post")),
        ("criar-json", "resposta de criacao sem numero reprova", lambda: red([base, new], post_out="{}")),
        ("lista-vazia", "lista de releases vazia reprova", lambda: red([]) and red("[]")),
        ("json-inesperado", "resposta fora da forma esperada reprova",
         lambda: all(red(bad) for bad in ('{"message": "x"}', "[[", '[{"a": 1}]', [1], [base, no_date],
                                          [base, dict(new, prerelease="false")]))
         and red([base, new], issues=[1]) and red([base, new], issues=[dict(_issue("2.20.7"), user="x")])),
        ("fixada-ausente", "versao fixada fora da lista reprova", lambda: red([new])
         and refused(lambda: ask([_release("v2.20.6", prerelease=True), new]))),
        ("tool-versions-valido", "comentario, outra ferramenta e CRLF sao aceitos",
         lambda: pinned_of(b"# nota\r\ngolang 1.25\r\ngoreleaser 2.20.6 # x\r\n") == "2.20.6"),
        ("tool-versions-invalido", "BOM, latest, faixa, duplicata, vazio e ausente reprovam",
         lambda: all(refused(lambda d=d: pinned_of(d)) for d in (
             b"\xef\xbb\xbfgoreleaser latest\ngoreleaser 2.20.6\n", b"goreleaser latest\n",
             b"goreleaser ~> v2\n", b"goreleaser 2\n", b"goreleaser 2.20.6 latest\n",
             b"goreleaser 2.20.6\ngoreleaser 2.20.6\n", "goreleaser\u00a02.20.6\n".encode(), b""))
         and red([base], pin=None)),
    ]

    failed = 0
    for name, sentence, fn in cases:
        try:
            ok = fn()
        except Exception as exc:  # um caso quebrado e um caso reprovado
            ok, sentence = False, f"{sentence} ({type(exc).__name__})"
        failed += not ok
        print(f"{'ok' if ok else 'FAIL'} {name}: {sentence}")
    print(f"goreleaser-update-notice --self-test: {len(cases) - failed}/{len(cases)}")
    return 1 if failed or not cases else 0


if __name__ == "__main__":
    for stream in (sys.stdout, sys.stderr):
        stream.reconfigure(encoding="utf-8")
    sys.exit(main())

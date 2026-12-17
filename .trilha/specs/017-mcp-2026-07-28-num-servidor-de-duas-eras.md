---
id: 017-mcp-2026-07-28-num-servidor-de-duas-eras
title: MCP 2026-07-28 num servidor de duas eras
status: done
issue: 21
assets:
  - superfície MCP do trilha-spec
trust_boundaries:
  - host MCP → trilha-spec mcp (stdio)
controls:
  - ASVS V2 validação de entrada
evidence:
  - make test
  - go test -race ./...
  - govulncheck ./...
---

# MCP 2026-07-28 num servidor de duas eras

- **Issue**: #21 — a issue é a fonte do escopo e registra, com citação, o que a especificação diz.
- **Branch**: `spec-mcp-2026-07-28`
- **Versão**: 0.4.2 (patch, como a 0.4.1 que também mudou a superfície MCP: o protocolo continua 0.4)

## Por quê

Hosts MCP que adotam a revisão 2026-07-28 abrem a conexão sem `initialize`. Hoje eles caem no
fallback de stdio (`server/discover` recebe -32601 e o cliente volta ao `initialize`), o que
funciona, mas um cliente só-moderno falha e o servidor fica fora da revisão corrente.

## O que muda

`trilha-spec mcp` vira servidor de duas eras, como prescreve basic/versioning ("A dual-era
server selects its behavior from how the client opens"): `initialize` mantém a semântica
antiga, byte a byte; requisição com `_meta` moderno é atendida sem estado. Novo símbolo público
só aditivo: `mcp.ModernVersions`. Detalhe em `docs/protocol.md` §8.

## Fora de escopo

Extensão de tasks, `subscriptions/listen`, MRTR (`input_required`), logging por requisição,
paginação, `instructions`: opcionais e sem uso num servidor stdio só de ferramentas.

## Jornada e risco

Jornada: um agente (Claude Code, Cursor, `ai.Agent`) lista e chama as ferramentas do
protocolo. Pior impacto: um cliente das revisões antigas deixar de conectar. Mitigação: goldens
gravados da 0.4.1 e a matriz antiga intocada.

## Segurança (SSDF / ASVS)

Fronteira: host MCP → processo local por stdio. Entrada nova: `_meta` e `arguments` validados
antes de qualquer ferramenta (tipo e presença; `arguments` precisa ser objeto). Nenhuma
ferramenta nova, nenhuma escrita nova; as de escrita seguem só com `--write`.

## Aceitação

- **SC-001** Cliente 2026-07-28 descobre, lista e chama sem `initialize` (exemplos oficiais como fixture).
- **SC-002** Versão desconhecida → -32022 com `supported`/`requested`; `_meta` ausente ou malformado → -32602.
- **SC-003** As três revisões antigas respondem igual à 0.4.1 (goldens).
- **SC-004** `make test`, `go test -race ./...` e `govulncheck ./...` (go1.26.12) verdes.

## Números ao fechar

`go test -count=1 ./...`: 81 passaram, 0 falharam, 1 pulou (`TestVersionMatchesReleaseTag`, só roda com `RELEASE_TAG`).
`go test -race ./...` verde; `govulncheck ./...` com go1.26.12: nenhuma vulnerabilidade.

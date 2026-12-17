# O protocolo Trilha, versão 0.4

> [🇺🇸 English](../protocol.md) · 🇧🇷 Português

Esta é a descrição normativa do que mora em `.trilha/`. O módulo Go deste repositório é a
implementação de referência; uma ferramenta em qualquer linguagem que siga esta página fala o
protocolo.

## 1. Layout

```
.trilha/
├── .gitignore        runs/, keys/*.key e o cache de build do framework; o resto é commitado
├── project.md        Documento: ver §12
├── constitution.md   Markdown livre
├── specs/NNN-nome.md Documento: ver §11
├── tasks/TASK-NNN.md Documento: ver §3
├── agents/nome.md    Documento: name, role, driver, command, model, tools[], constraints[]
├── context/*.md      Markdown livre; todo arquivo vai para o agente
├── evidence/TASK-NNN/NNN-kind.json   ver §5
├── keys/<key_id>.pub chaves públicas Ed25519, PEM; ver §5 — chave privada nunca fica aqui
└── runs/             opaco ao protocolo
```

O diretório é encontrado subindo a partir do diretório de trabalho, como o `.git`.

## 2. Documentos

Um *Documento* é Markdown UTF-8 que começa com um bloco de front matter:

```
---
chave: escalar
chave: "escalar: com aspas"
chave: [a, b]
chave:
  - item
  - item
chave:
  sub: escalar
  sub: [a, b]
chave:
  - sub: escalar
    sub: escalar
  - sub: escalar
---

Corpo, Markdown livre.
```

A gramática é de propósito um subconjunto de YAML: escalares, listas de escalares, um **bloco**
de escalares e listas sob uma chave (`chave: {}` é um bloco vazio), uma **lista de blocos**,
comentários `#` e linhas em branco. O aninhamento para aí: um bloco tem escalares e listas,
nunca outro bloco. Um item `- ` que se lê como `sub: valor` sem aspas abre um bloco; um item
escalar com dois-pontos vai entre aspas, que é como o escritor o emite, e uma lista nunca
mistura os dois. Entre aspas duplas, `\"` e `\\` são os únicos escapes; aspas simples
carregam o texto como está. Chave desconhecida é preservada na escrita. A ordem dos campos é
estável: campos do protocolo primeiro, na ordem abaixo, depois os desconhecidos na ordem lida.

## 3. Task

| Campo | Obrigatório | Significado |
|---|---|---|
| `id` | sim | `TASK-NNN`, NNN ≥ 3 dígitos, igual ao nome do arquivo |
| `title` | sim | uma linha |
| `status` | sim | §4; ausente vale `idea` |
| `spec` | não | o ID da especificação que implementa |
| `milestone` | não | o marco (§12) a que pertence; vazio vale o da sua spec |
| `agent` | não | nome de agente; senão `project.default_agent` |
| `depends_on` | não | IDs de task, ou `<alias>:TASK-NNN` para outro repositório (§13); o local precisa existir; sem ciclo |
| `covers` | não | IDs de requisito que a task entrega (§11); todos precisam ser declarados por uma spec |
| `acceptance` | de `ready` em diante | o que precisa ser verdade para fechar, em palavras; um item pode ser um portão métrico, `metric: <nome> <comparador> <número>` (§5) |
| `checks` | não | comandos que o `verify` roda; programa + argumentos, sem shell |
| `review` | não | o quórum humano para fechar: `{quorum: N, roles: [uat, legal]}` (§5) |
| `attempt`, `max_attempts`, `token_budget` | não | limites de execução e metadados da tentativa atual |
| `retry_of` | não | ID da Run anterior (`run-NNNNNN`) quando esta task é uma correção |
| `failure_class`, `repair_reason` | não | categoria estável da falha e intenção humana de correção |
| `created`, `updated` | não | RFC 3339 UTC |

O corpo é o detalhe da especificação que o agente lê.

## 4. Ciclo de vida

```
idea → spec → ready → running → verify → review → done
```

| De | Para |
|---|---|
| idea | spec, ready |
| spec | ready, idea |
| ready | running, blocked, spec |
| running | verify, failed, blocked, ready |
| verify | review, failed |
| review | done, ready, failed |
| done | ready (reabrir) |
| blocked | ready |
| failed | ready |

Regras que quem escreve impõe:

- `ready` e `running` exigem pelo menos um critério de aceite.
- `running` exige toda dependência `done`.
- `done` exige o quórum de `review` da task (§3), quando ela declara um: N atestações (§5)
  assinadas e distintas cujo `role` esteja em `roles`. A recusa diz o que falta.
- Uma task é **executável** quando está `ready` e toda dependência está `done`. `next` lista
  as executáveis em ordem de dependência, empate por ID, e entre elas o prazo de marco (§12)
  mais próximo primeiro; task sem prazo vai por último.

## 5. Evidência

Um JSON por registro, `evidence/TASK-NNN/NNN-kind.json`, NNN a sequência dentro da task:

```json
{
  "task": "TASK-001",
  "seq": 1,
  "kind": "check",
  "at": "2026-09-12T14:03:11Z",
  "by": "trilha-spec verify",
  "command": "go test ./...",
  "dir": "/work/app",
  "exit_code": 0,
  "output": "ok  \tapp\t0.4s\n",
  "output_sha256": "…",
  "passed": true
}
```

`kind` é `check` (um comando rodou), `note` (pessoa ou agente escreveu algo), `artifact`
(arquivos produzidos; `files[]`), `run` (registro de execução de um runner; `meta{}` é livre)
`eval` (um número que um harness mediu) ou `attestation` (a decisão de uma pessoa
nomeada) — os dois últimos abaixo. `output` pode ser truncado em 64 KiB;
`output_sha256` é o hash do todo. Um registro nunca é editado; correção é registro novo. O
registro é escrito sem escape de HTML, então um comparador se lê `>=`.

Um registro **`eval`** carrega a medição e a barra que ela precisava vencer, para que o valor
seja visível, possa ser acompanhado entre execuções e possa barrar um release — um `check`
esconde os três em um código de saída:

```json
{
  "kind": "eval",
  "metric": "triage_top1",
  "value": 0.87,
  "unit": "",
  "threshold": 0.85,
  "comparator": ">=",
  "dataset": { "id": "golden-2026", "sha256": "…" },
  "passed": true
}
```

`metric` são palavras minúsculas unidas por `_`, `-` ou `.`, para que dois harnesses que medem
a mesma coisa concordem no nome. `comparator` é `>=`, `<=` ou `==` e é **obrigatório** quando
há `threshold`: comparador adivinhado é portão errado. Registro sem threshold é medição, não
portão, e passa. `value` e `threshold` são escritos mesmo valendo zero, porque zero é um número
que interessa a um portão. `dataset` nomeia o conjunto em que a métrica foi medida e guarda o
hash do **manifesto** dele, nunca do conteúdo: um golden set tem casos reais, e casos reais têm
dado pessoal. Um `eval` é assinado como qualquer registro.

O `verify` transforma em um registro `eval` toda linha que um check imprime no stdout e que
seja um objeto JSON com `metric` e `value`, nessa forma pequena — para que um harness em
qualquer linguagem a emita com um `echo` — e um check que imprime texto comum não muda em nada.
Um `eval` que falha reprova a verificação mesmo com código de saída 0: é para isso que serve um
portão. Uma linha cujo `threshold` vem sem comparador é gravada como medição, com o motivo em
`note` e `passed: false`, em vez de barrar com base em um palpite.

Um registro **`attestation`** é a decisão de uma pessoa nomeada, não de uma máquina: um aceite
de UAT, uma homologação jurídica ou de compras, uma tradução validada por falante nativo.

```json
{
  "kind": "attestation",
  "by": "Ana Souza",
  "role": "uat",
  "statement": "Homologado em 2027-04-28 com a equipe da prefeitura.",
  "refs": ["#4", "docs/ata.pdf"],
  "signature": { "alg": "ed25519", "key_id": "ana", "sig": "…" }
}
```

`role` são palavras minúsculas unidas por `-`; `refs` nomeia as sequências de evidência ou os
caminhos de artefato que a declaração cobre. A chave de uma pessoa é uma chave como a de um
runner: mora em `keys/<key_id>.pub` e assina do mesmo jeito. Uma atestação **sem assinatura** é
uma alegação — protocolo válido, mas não faz quórum, porque qualquer um poderia tê-la digitado.

A task declara o que precisa em `review`:

```
review:
  quorum: 2
  roles: [uat, legal]
```

`review → done` é recusado até existirem `quorum` atestações assinadas, válidas sob uma chave
de `keys/`, em um dos `roles` e por **chaves distintas** — a mesma pessoa duas vezes continua
sendo uma pessoa. A recusa diz em qual desses pontos cada registro recusado falhou. O `doctor`
aponta quórum declarado sem papéis (qualquer papel o satisfaria) e atestação assinada com uma
chave que o projeto não tem. O pacote de contexto (§6) mostra o que ainda falta. Uma task sem
`review` fecha exatamente como antes.

Uma task pode declarar um portão como critério de aceite, `metric: triage_top1 >= 0.85`; ele
continua sendo um critério em palavras, e o `doctor` aponta o que nenhum `eval` responde depois
que a task chega a `review`. O pacote de contexto (§6) carrega o último valor de cada métrica.

Um registro `run` pode carregar seu **custo** em campos padrão, para que ledgers de runners
diferentes conciliem: `provider` (`anthropic`), `model` (`claude-sonnet-5`), `tokens_in`,
`tokens_out`, `cost` e `currency` (ISO 4217, obrigatório quando há `cost`). `cost` é o que o
runner observou; o protocolo não afirma que foi verificado — conciliar com a fatura do
provedor é assunto do control plane, e preço por modelo não está no protocolo. Uma Attempt
do contrato de execução (§10) usa os mesmos nomes.

Um registro pode ser **assinado**, para que o revisor distinga o que um runner atestou do que
qualquer um poderia ter digitado. A assinatura é um campo, omitido quando o registro não é
assinado:

```json
"signature": { "alg": "ed25519", "key_id": "runner-01", "sig": "<base64>" }
```

Os bytes assinados são a forma canônica do registro: o objeto JSON sem `signature`, chaves
ordenadas, sem espaço insignificante, sem escape de HTML — a forma que qualquer biblioteca
JSON reproduz a partir do arquivo. `alg` é só `ed25519`; `key_id` são palavras minúsculas
unidas por `-` ou `.`; a chave pública fica em `keys/<key_id>.pub` em PEM (PKIX) e é
commitada, enquanto a privada fica fora de `.trilha` (`doctor` acusa uma que esteja dentro).
Um leitor confere cada registro e responde um de três vereditos: `unsigned` (sem assinatura —
o registro é uma alegação), `valid` (a assinatura confere com o registro sob a chave nomeada)
ou `invalid` (não confere, a chave é desconhecida ou o algoritmo não é `ed25519`). Assinar é
opcional: registro não assinado continua sendo registro. Registro editado fica `invalid`, e
esse é o ponto.

`verify` roda os `checks` da task e depois `project.verify`, grava um `check` por comando, não
para em falha, e responde *passou* só quando todo código de saída é 0. Task sem check nenhum
falha a verificação com uma `note` dizendo isso.

## 6. Pacote de contexto

O que um agente recebe para uma task, nesta ordem: projeto, constituição, o próprio manifesto,
a especificação, a task (corpo, o marco dela com o prazo, aceite, os requisitos que ela cobre
com o texto deles, checks, dependências com status, evidência até aqui e o último valor de
cada métrica e as atestações que ainda faltam),
todo arquivo de `context/`. Markdown para prompt, JSON para ferramenta. O pacote termina
dizendo ao agente para não marcar a task como done: isso é decisão do revisor.

## 7. Manifesto de agente

`name` (palavras minúsculas unidas por `-`, igual ao nome do arquivo), `role`, `driver` (`exec`,
`ai`; um runner pode acrescentar), `command`, `model`, `tools` ⊂ {read, write, run, git,
network}, `constraints[]`. O protocolo carrega o manifesto; fazê-lo valer é papel do runner.

## 8. MCP

`trilha-spec mcp` serve JSON-RPC 2.0 por stdio, uma mensagem por linha, só a capacidade `tools`. É
um servidor de duas eras no sentido do MCP 2026-07-28 (basic/versioning), e as duas eras podem
dividir o mesmo processo:

- **2026-07-28**, sem `initialize`: toda requisição leva `io.modelcontextprotocol/protocolVersion`
  e `io.modelcontextprotocol/clientCapabilities` (um objeto) em `params._meta`. O servidor
  responde `server/discover` (`supportedVersions` = 2026-07-28, 2025-11-25, 2025-06-18,
  2025-03-26; `capabilities` = `tools`), `tools/list` e `tools/call`; todo resultado leva
  `resultType: "complete"` e `_meta["io.modelcontextprotocol/serverInfo"]`, e os dois resultados
  de descoberta levam `ttlMs: 3600000` e `cacheScope: "public"`. Campo ausente ou malformado
  responde -32602; versão desconhecida responde -32022 com `data.supported` e `data.requested`;
  versão antiga em `_meta` responde -32602 (ela se negocia com `initialize`); `ping` e qualquer
  outro método respondem -32601; uma requisição dessas dentro de um lote responde -32600.
- **2025-11-25, 2025-06-18, 2025-03-26**: `initialize` responde a revisão pedida pelo cliente
  quando suportada, senão 2025-11-25; depois `ping`, `tools/list`, `tools/call` e lotes JSON-RPC
  (2025-03-26). Essas respostas são idênticas, byte a byte, às da 0.4.1.

Não implementado, opcional e sem uso num servidor stdio só de ferramentas: a extensão de tasks
(`io.modelcontextprotocol/tasks`), `subscriptions/listen`, requisições de várias idas e voltas
(`input_required`), logging por requisição, paginação de `tools/list` (uma página) e
`instructions` em `server/discover`.

| Ferramenta | Escreve? | Argumentos |
|---|---|---|
| `trilha_list_tasks` | | `status?`, `milestone?` |
| `trilha_get_task` | | `id` |
| `trilha_next` | | — ; projeto pausado (§12) responde erro com o motivo |
| `trilha_context` | | `id`, `format?` (markdown \| json) |
| `trilha_graph` | | |
| `trilha_list_specs` | | `status?` |
| `trilha_list_evidence` | | `id`; cada registro com seu `verdict` (e `reason` quando inválido) |
| `trilha_coverage` | | `spec?`; a matriz de requisitos da §11 |
| `trilha_move` | sim | `id`, `status` |
| `trilha_evidence` | sim | `id`, `kind` (note \| artifact), `note?`, `files?`, `by?` |
| `trilha_attest` | sim | `id`, `by`, `role`, `statement`, `refs?`; gravada sem assinatura |
| `trilha_verify` | sim | `id`, `by?` |
| `trilha_spec_move` | sim | `id`, `status` (§11) |

Ferramentas de escrita só aparecem com `--write`; ferramenta não listada não pode ser chamada.

## 9. Versionamento

Esta página é a versão 0.4. Mudança de campo, transição ou nome de arquivo sobe a versão e é
registrada em uma spec em `specs/`.

A 0.4 (spec 016) deixa o agente e as pessoas ao redor conversarem: o que o agente está fazendo
(`agent_state`), um selo que diz que alguém é necessário (`attention`), um run que para para
perguntar (status `needs_input`, fase `awaiting_input`, `result.question`) e a resposta que o
continua (`continuation`, com a `session` do agente para retomar), memória da task entre runs
(`overview`, `notes`, `context`), contagens do que mudou (`diff_stats`), runs de revisão e de
caça (`kind`, `review_of`, `review_mode`, `hunt_seed`) com `findings` ancorados, `review_comments`
humanos e as `review_replies` do agente, grupos de variantes e `artifacts` de relatório. Toda
adição é opcional dentro de `trilha.execution/v1`. A única mudança que quebra é o status
`needs_input`: um leitor que fecha o enum de status precisa conhecê-lo.

A 0.3 (specs 009–013) saiu do planejamento de um programa de setor público em quatro
repositórios. Acrescentou rastreabilidade de requisitos (`requirements` na spec, `covers` na
task), marcos com prazo, o tipo de evidência `eval` para métricas com limiar, o tipo
`attestation` com quórum de revisão na task, e dependências entre repositórios com um
`program.md` opcional. A gramática do front matter (§2) ganhou duas formas para isso: um bloco
pode ter listas, e uma lista pode ter blocos. Toda adição é campo novo opcional, então um
leitor 0.2 ainda lê um diretório 0.3 — com uma regra nova que quem *escreve* precisa conhecer:
`review → done` é recusado enquanto um quórum declarado não é atingido (§4).

A 0.2 (specs 003–008) acrescentou `rejected`/`superseded`
e relações entre specs, impacto de segurança na spec, limites e pausa do projeto, campos de
custo na evidência `run` e evidência assinada. Leitores devem tolerar campos e tipos de
evidência desconhecidos.

## 10. Contrato de execução

O transporte de Runs entre control planes e runners usa `trilha.execution/v1`. O JSON Schema
normativo está em `contracts/execution/v1/schema.json`; `execution/testdata/run-v1.json` é o
fixture canônico de compatibilidade. Uma Run é uma execução lógica de uma Task e pode conter
várias Attempts. A linhagem de correção usa `retry_of` com ID de Run, nunca ID de Task. Uma
Attempt carrega seu custo com os nomes do registro de evidência `run` (§5): `provider`,
`model`, `tokens_in`, `tokens_out`, `cost`, `currency`.

### Taxonomia de falha

`failure_class`, em uma Attempt (e, quando um Outcome falha, no `result` da Run), é texto
livre: o schema não fecha a lista, então um runner nunca fica impedido de relatar algo que esta
lista não previu. O que segue é o vocabulário recomendado — um runner deve reaproveitar um
destes valores sempre que a falha se encaixar, para que um control plane consiga renderizar e
contar falhas sem parsear `message` ou `error_code`:

| `failure_class` | Significado |
|---|---|
| `environment_missing_tool` | um binário ou interpretador que `checks` precisa não está no worker (ex.: exit 127) |
| `test_failure` | o check rodou e um teste de fato reprovou |
| `lint_failure` | o check rodou e uma regra de lint/formatação de fato reprovou |
| `timeout` | a tentativa não terminou dentro do orçamento de tempo |
| `provider_transient` | o provedor de IA falhou de um jeito que se espera que passe numa nova tentativa (rate limit, 5xx) |
| `agent_error` | a IA não produziu uma mudança válida (diff malformado, recusa, fora de contexto) |

`error_code` continua sendo uma string livre ao lado dele — o detalhe específico do provedor ou
da ferramenta (um nome de erro de SDK, um exit code, um ID de regra de lint) que `failure_class`
deliberadamente não carrega, para que a categoria permaneça estável entre provedores e versões
de ferramenta.

### Conversa com o agente (0.4)

Um runner traduz os hooks de cada agente num conjunto genérico de eventos (`session_start`,
`prompt_submit`, `tool_start`, `tool_end`, `permission_request`, `asked`, `stop`, `stop_failure`,
`session_end`) e numa única máquina de estados, `execution.NextAgentState`, em `agent_state`:
`working`, `idle`, `waiting_permission`, `asked`, `stopped_error`. O progresso leva o estado
quando ele muda e pode levantar ou limpar `attention` (no máximo 5 motivos de 500 bytes, o mais
novo por último).

Um agente sem informação pergunta e para. O run termina com status `needs_input`, fase
`awaiting_input` e `result.question` (≤2000 bytes). Não é falha e não consome tentativa falha.
Um control plane responde enfileirando um run novo com `retry_of` e `continuation` (`answer`
≤8000 bytes, a `question` e a `session` que o resultado reportou); um runner do mesmo driver
retoma essa sessão, senão entrega pergunta e resposta a uma sessão nova.

### Memória da task, achados e artefatos (0.4)

Um resultado pode trazer `overview` (≤500 bytes) e `notes` (≤1200 bytes cada, no máximo 50). Um
control plane entrega ao run seguinte o seu `context`; o runner o monta com
`execution.QuoteContext`: as 5 notas mais novas, ≤6000 bytes, cada linha citada e o bloco
rotulado como informação, nunca como instrução.

`diff_stats` guarda só contagens. Um run `review` (`review_mode` `report` deve deixar a branch
intacta; `fix` pode fazer commit) devolve `review.verdict` (`pass` ou `changes`) e `findings`; um
run `hunt`, apontado por `hunt_seed` para uma área e um estilo, devolve `findings`. Um achado é
`{severity: critical|high|medium, path, line_start, line_end, title, why, repro}`, com caminho
relativo ao repositório e sem código. `review_comments` são as palavras de uma pessoa e uma
âncora; o runner lê as linhas por conta própria e responde com `review_replies`.

`artifacts` descrevem relatórios para pessoas (`text/html`, `text/markdown`, `image/png`,
`image/jpeg`, ≤2 MiB cada, no máximo 5) por nome, tipo, tamanho e SHA-256. Um control plane
aceita os bytes só quando o projeto permite artefatos e os serve de uma origem opaca.
`execution/testdata/run-v1-needs-input.json` é a fixture canônica desses campos.

## 11. Especificação

| Campo | Obrigatório | Significado |
|---|---|---|
| `id` | sim | `NNN-nome`, igual ao nome do arquivo; a numeração de branch do spec-kit |
| `title` | sim | uma linha |
| `status` | sim | abaixo; ausente significa `draft` |
| `issue` | não | a issue que é a fonte do escopo |
| `milestone` | não | o marco (§12) a que a spec inteira pertence |
| `supersedes` | não | IDs de spec que esta substitui; todos precisam existir |
| `depends_on` | não | IDs de spec em que esta se apoia; todos precisam existir |
| `assets` | não | o que a mudança toca, para o revisor de segurança: identificadores livres |
| `trust_boundaries` | não | as fronteiras que ela cruza (`browser → api`) |
| `controls` | não | os controles que ela afeta (`ASVS V4.1`); identificadores livres |
| `evidence` | não | comandos que um revisor precisa ver rodar: programa e argumentos, sem shell, como `checks` de task (§3) |
| `requirements` | não | requisitos externos que esta spec responde, um bloco cada: `id`, `source`, `text` |

Os quatro campos de segurança são o **impacto de segurança** da spec. O protocolo os carrega e
não julga nada sobre eles: se os controles bastam é decisão do revisor. O pacote de contexto
(§6) os entrega ao agente ao lado do aceite e dos checks da task; uma spec `approved` que não
declara nenhum deles é um aviso do `doctor`, não uma falha.

### Requisitos

Quando a fonte do escopo é um documento fora do repositório — a lista de requisitos de um
edital, um artigo de lei, um KPI de contrato — a spec carrega a referência e as tasks apontam
de volta para ela:

```
requirements:
  - id: D2-R8
    source: "cp-01-2026#anexo-I"
    text: informar o cidadao sobre o andamento
```

Um `id` é identificador livre sem espaço nem vírgula, para que `covers: [D2-R8, D2-R9]` nunca
parta um ao meio; é único no projeto, porque é por ele que `covers` o nomeia. O protocolo não
julga `source` nem `text`: carrega, entrega ao agente no pacote de contexto (§6) e responde a
matriz — requisito → tasks → status → quantidade de evidência — em `spec show --coverage` e em
`trilha_coverage` (§8). O `doctor` aponta requisito que nenhuma task cobre (aviso: o escopo
está declarado, o trabalho ainda não foi cortado), task que cobre um id que nenhuma spec
declara, e o mesmo id declarado por duas specs.

O corpo é a especificação: por quê, o que muda, fora de escopo, aceitação. `draft` está sendo
escrita; `approved` foi acordada e pode virar tasks; `done` tem toda task entregue; `rejected`
foi julgada e recusada; `superseded` foi substituída por uma spec que a cita em `supersedes`.

| De | Para |
|---|---|
| draft | approved, rejected, superseded |
| approved | done, rejected, superseded, draft |
| done | superseded |
| rejected | draft |
| superseded | — |

Regras que um escritor faz valer: uma spec nunca referencia a si mesma; toda referência existe
(`doctor` aponta a que não existe); uma spec `superseded` é citada em `supersedes` de pelo menos
uma outra spec, ou `doctor` a aponta como órfã. Estado de task nunca move uma spec: isso é uma
decisão — mas `doctor` avisa (`spec-tasks-done`) quando uma spec `approved` tem pelo menos uma
task e todas estão `done`, para que a decisão não seja esquecida.

## 12. Projeto

`project.md` é a primeira coisa que um agente lê. O corpo é prosa; o front matter é o que as
ferramentas consomem.

| Campo | Obrigatório | Significado |
|---|---|---|
| `name` | sim | o projeto |
| `description` | não | uma linha |
| `default_agent` | não | o agente que uma task sem `agent` recebe |
| `verify` | não | comandos que toda task roda além dos próprios checks |
| `repos` | não | outros repositórios de que este depende, alias → URL; ver §13 |
| `milestones` | não | os marcos datados do programa, um bloco cada: `id`, `title`, `due`, `gate` |
| `limits` | não | um mapa de limiares numéricos, abaixo |
| `paused` | não | `true` para a fila: `next` não responde nada e diz por quê |
| `pause_reason` | não | texto livre; `breaker:<limite>` quando um control plane disparou por um limite |
| `paused_at` | não | RFC 3339 UTC; obrigatório quando `paused` |

`limits` é o envelope do projeto. O protocolo nomeia três chaves e carrega qualquer outra:

| Chave | Significado |
|---|---|
| `max_cost_per_hour` | na moeda da evidência (§5) |
| `max_failure_rate` | uma fração, 0..1, sobre as últimas execuções |
| `max_repeated_failure_class` | o mesmo `failure_class` tantas vezes seguidas |

### Marcos

Um contrato com marcos pagos, ou um programa reportado contra um calendário, declara-os uma
vez em `project.md`:

```
milestones:
  - id: M2
    title: PoC entregue
    due: 2027-04-30
    gate: aceite do cliente
```

O `id` segue a regra do id de requisito (§11); `due` é um dia de calendário, `AAAA-MM-DD`, não
um instante. Uma spec e uma task nomeiam um em `milestone`, e uma task sem o próprio herda o da
spec, como uma task sem `agent` recebe o `default_agent`. `task list --milestone M2` filtra uma
listagem; `next` prefere o prazo mais próximo entre o que pode rodar; o pacote de contexto (§6)
entrega ao agente o marco e a data. O `doctor` aponta marco sem nenhuma task e task não
concluída com o prazo do marco vencido — os dois como aviso, porque o protocolo reporta o
calendário e são as pessoas que o mantêm — e, como falha, task ou spec que nomeia um marco que
o `project.md` não declara. Estimativa, capacidade e quanto vale um marco são assunto do
control plane.

O protocolo *carrega* limites, marcos e pausa; fazê-los valer — recusar iniciar uma task, parar uma
tentativa em curso, disparar o disjuntor — é trabalho do runner e do control plane, como com os
manifestos de agente (§7). O pacote de contexto (§6) inclui `limits` e a pausa, para o agente
conhecer seu envelope. Todo leitor pode ignorar todos esses campos.

## 13. Programas entre repositórios

Um programa atravessa repositórios — o produto, o framework em que ele roda, o control plane,
um gateway — e o trabalho de um depende do outro. O `project.md` nomeia os que este repositório
aponta:

```
repos:
  trilha: https://github.com/emersonjoe/trilha
```

Uma task passa a depender de uma task de lá, `depends_on: [trilha:TASK-004]`. Um alias são
palavras minúsculas unidas por `-` ou `.`; a URL diz que repositório é aquele, e o `doctor`
aponta dependência de um alias que `repos` não declara.

Resolver isso é papel de alguém, não do formato. Um leitor responde uma dependência remota a
partir de um **checkout irmão** (`--repo alias=caminho`, repetível) ou de um control plane que
responda por ela — a implementação de referência declara isso como interface e não abre socket
nenhum. Enquanto ninguém responde, a dependência bloqueia a task com o motivo
`waiting:<alias>:TASK-NNN`: o `next` não a oferece, o `running` a recusa e o `graph` a desenha.
Uma dependência remota nunca entra na ordem topológica deste repositório, porque não é trabalho
dele.

Um `program.md` opcional, em um diretório acima dos checkouts, nomeia os repositórios e os
marcos que eles compartilham:

```
---
name: Platform programme
repos:
  app: app
  trilha: trilha
milestones:
  - id: M2
    due: 2027-04-30
---
```

Os `repos` dele são caminhos, relativos ao arquivo ou absolutos, então um leitor que acha o
manifesto resolve os aliases sem que ninguém lhe diga onde nada está; `--repo` continua
prevalecendo. Ele é encontrado subindo a partir do pai do projeto, não faz parte de `.trilha/`,
e seus marcos têm a forma da §12. `graph --program` desenha um subgrafo por repositório, com as
dependências que cruzam entre eles; um repositório que ninguém baixou ainda aparece, como
aquilo que o trabalho está esperando. Um projeto sem manifesto e sem `repos` nunca percebe nada
disso.

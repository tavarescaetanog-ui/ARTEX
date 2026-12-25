# RSI — lições e lacunas de skill

Aprendizado com humano no laço. O sistema **registra** lacunas sozinho, mas **não altera
skills nem automação**: quem promove é o operador.

## Fluxo

1. Fim do run: o hook `rsi.RecordFromRun` (ou `workers/rsi/extract_gaps.py`) classifica passos
   objetivos e grava em `lessons` com `status = pending`.
2. O operador vê a fila em **Lacunas de skill** e aprova ou rejeita.
3. Só `approved` entra no prompt do planner, em bloco curto com cap de caracteres.
4. Toda injeção é logada com os ids injetados.

`pending` nunca entra no contexto. `rejected` sai da view `skill_gaps`.

## Tipos de lacuna

| gap_type | Sinal | confidence base |
|---|---|---|
| `missing_tool` | ferramenta ausente no PATH | 0,9 |
| `skill_failure` | ferramenta falhou com erro | 0,6 |
| `manual_intervention` | operador precisou agir | 0,5 |
| `slow_path` | passo acima de 5 min | 0,4 |
| `wrong_output` | saída inconsistente | — |

## API

| Rota | Método | Papel |
|---|---|---|
| `/api/skill-gaps` | GET | operador — lista gaps + lições pendentes |
| `/api/skill-gaps/{id}/approve` | POST | operador — aprova |
| `/api/skill-gaps/{id}/reject` | POST | operador — rejeita |

Só a partir de `pending`. Revisar duas vezes devolve 404. O revisor vem do header
`X-Operator`, com fallback `operator`.

## Modo shadow

A injeção é textual e não muda skill, script nem parâmetro. Desligar é remover a chamada
de `BuildInjection` no planner — nada persiste além do log.

## Limitações

- Extração por regra objetiva: não julga se a saída estava **correta**, só se falhou, faltou
  ou demorou.
- Deduplicação por `(skill, gap_type, trigger)` colapsa ocorrências parecidas em uma linha
  com contagem.
- Lição aprovada não é revalidada: se a ferramenta entrar no worker depois, ela continua
  injetada até alguém rejeitar.
- Sem conjunto de regressão congelado, aprovar em lote tende a acumular ruído no prompt.

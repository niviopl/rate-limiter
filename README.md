# rate-limiter

Rate Limiter em Go que funciona como middleware HTTP, limitando requisições
por IP ou por token de acesso (header `API_KEY`), com persistência em
Redis e bloqueio temporário configurável para quem excede o limite.

## Arquitetura

O projeto é dividido em três camadas desacopladas:

```
cmd/server            -> entrypoint: monta config, Redis, limiter e HTTP server
internal/config       -> leitura de configuração via variáveis de ambiente / .env
internal/limiter      -> regra de negócio do rate limiter (Strategy pattern)
internal/middleware   -> adapta requisições HTTP para a regra de negócio
```

- **`internal/limiter.Store`** é a interface (Strategy) de persistência.
  `Limiter` (a regra de negócio) só conhece essa interface, nunca uma
  tecnologia concreta.
  - `RedisStore` implementa `Store` usando Redis (obrigatório pelo desafio).
  - `MemoryStore` implementa `Store` em memória, usada nos testes e como
    exemplo de que trocar o backend de persistência é só uma questão de
    implementar `Store` e injetar a nova implementação em
    `limiter.NewLimiter(store)` — nenhum outro código muda.
- **`internal/limiter.Limiter`** contém a regra de negócio pura (conta
  requisições na janela de 1 segundo, bloqueia quando excede o limite, e
  respeita o bloqueio enquanto ele durar). Não sabe nada de HTTP.
- **`internal/middleware.RateLimit`** é o middleware HTTP: lê o header
  `API_KEY` e o IP do cliente, decide qual limite/tempo de bloqueio se
  aplica (token tem precedência sobre IP) e traduz uma negação em
  `429 Too Many Requests` com o corpo exigido pelo desafio.

### Regra de precedência (Token > IP)

Se a requisição tiver o header `API_KEY: <token>`, o limite e o tempo de
bloqueio usados são sempre os do token (o `RATE_LIMITER_TOKEN_LIMIT`
padrão, ou o valor específico do token em `RATE_LIMITER_TOKEN_LIMITS`),
mesmo que o IP de origem já esteja bloqueado por exceder o limite de IP.
Sem o header, a requisição é limitada pelo IP de origem.

## Configuração

Toda a configuração é feita por variáveis de ambiente, que podem vir de um
arquivo `.env` na raiz do projeto (veja [`.env.example`](.env.example)):

| Variável                             | Descrição                                                              | Padrão      |
|---------------------------------------|--------------------------------------------------------------------------|-------------|
| `SERVER_PORT`                         | Porta HTTP do servidor                                                   | `8080`      |
| `REDIS_HOST`                          | Host do Redis                                                            | `localhost` |
| `REDIS_PORT`                          | Porta do Redis                                                           | `6379`      |
| `REDIS_PASSWORD`                      | Senha do Redis                                                           | *(vazio)*   |
| `REDIS_DB`                            | Índice do banco Redis                                                    | `0`         |
| `RATE_LIMITER_IP_LIMIT`               | Máximo de requisições por segundo por IP                                 | `10`        |
| `RATE_LIMITER_IP_BLOCK_DURATION`      | Tempo de bloqueio de um IP infrator, em segundos                         | `300`       |
| `RATE_LIMITER_TOKEN_LIMIT`            | Máximo de requisições por segundo para um token sem override específico  | `100`       |
| `RATE_LIMITER_TOKEN_BLOCK_DURATION`   | Tempo de bloqueio de um token infrator, em segundos                      | `300`       |
| `RATE_LIMITER_TOKEN_LIMITS`           | JSON `{"token": limite}` com overrides por token específico              | `{}`        |

Exemplo de `RATE_LIMITER_TOKEN_LIMITS`:

```
RATE_LIMITER_TOKEN_LIMITS={"abc123":100,"vip-token":150}
```

## Como trocar a estratégia de persistência

1. Implemente a interface `limiter.Store` (`Increment`, `Block`,
   `IsBlocked`) para o novo backend — veja `internal/limiter/redis_store.go`
   e `internal/limiter/memory_store.go` como referência.
2. Em [`cmd/server/main.go`](cmd/server/main.go), troque a linha
   `store := limiter.NewRedisStore(...)` pela nova implementação.

Nenhuma outra parte do sistema (regra de negócio ou middleware HTTP)
precisa mudar.

## Executando com Docker

Pré-requisitos: Docker e Docker Compose.

```bash
docker compose up --build
```

Isso sobe o Redis e a aplicação (porta `8080`). Teste com:

```bash
curl -i http://localhost:8080/
```

Repita a chamada mais vezes que o limite configurado (`RATE_LIMITER_IP_LIMIT`,
padrão 10/s) e a resposta passa a ser `429`:

```
HTTP/1.1 429 Too Many Requests

you have reached the maximum number of requests or actions allowed within a certain time frame
```

Para usar um token (limite maior, definido em `RATE_LIMITER_TOKEN_LIMITS`
no `docker-compose.yaml`):

```bash
curl -i -H "API_KEY: vip-token" http://localhost:8080/
```

Para encerrar:

```bash
docker compose down
```

## Rodando os testes automatizados

Os testes não dependem de um Redis real rodando: `RedisStore` é testado
com um Redis em memória embutido no processo de teste (`miniredis`), e a
regra de negócio (`Limiter`) e o middleware são testados com a estratégia
`MemoryStore`. Isso mantém os testes rápidos e determinísticos, além de
demonstrar na prática o desacoplamento do Strategy pattern.

Via Docker Compose (não requer Go instalado na máquina):

```bash
docker compose run --rm tests
```

Localmente, com Go instalado:

```bash
go test ./... -v
```

Os testes cobrem, entre outros:

- Limite por IP sendo respeitado e o bloqueio persistindo enquanto durar.
- IPs/tokens diferentes sendo tratados de forma independente.
- **Precedência de token sobre IP**: um IP já bloqueado continua sendo
  negado sem token, mas requisições da mesma origem com um `API_KEY`
  válido são aceitas de acordo com o limite do token
  (`TestRateLimit_TokenTakesPrecedenceOverIP`).
- Resposta `429` com o corpo exato exigido pelo desafio.

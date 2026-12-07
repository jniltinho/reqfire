// pt-BR strings of the config screens (merged over locales/pt-BR.js by i18n.js)
export default {
  // new run
  'Advanced form: every option of a test.': 'Formulário avançado: todas as opções de um teste.',
  'Select a scenario…': 'Selecione um cenário…',
  'Select a plan…': 'Selecione um plano…',
  'Plan {name}': 'Plano {name}',
  'Choose a plan': 'Escolha um plano',
  'Choose what to test': 'Escolha o que testar',
  '{n} requests': '{n} requisições',
  '{what} · {users} simultaneous users · {per} per level': '{what} · {users} usuários simultâneos · {per} por etapa',
  'This test will send load to {host}.': 'Este teste enviará carga para {host}.',
  'Start the test?': 'Iniciar o teste?',
  'share of the requests of this scenario': 'proporção de requisições deste cenário',
  'Weight: share of the requests of this scenario.': 'Peso: proporção de requisições deste cenário.',
  'Remove scenario': 'Remover cenário',
  'Simultaneous users (agents) per level': 'Usuários simultâneos (agentes) por etapa',
  'Each level runs after the previous one, with its own statistics. Each user (agent) sends requests at the same time as the others.':
    'Cada etapa roda depois da anterior, com estatísticas próprias. Cada usuário (agente) envia requisições ao mesmo tempo que os outros.',
  'Load: each user sends one request after the other': 'Carga: cada usuário envia uma requisição atrás da outra',
  'e.g. 30s, 2min': 'ex.: 30s, 2min',
  'Time to bring all the users of a level in, gradually.': 'Tempo para colocar todos os usuários da etapa, aos poucos.',
  'Pause of each user between two requests.': 'Pausa de cada usuário entre duas requisições.',
  'Stop the test if the errors pass (%)': 'Parar o teste se os erros passarem de (%)',
  'Measured over 10 s; 0 never stops.': 'Medido a cada 10 s; 0 nunca para.',
  'Pass criteria (SLO)': 'Critérios de aprovação (SLO)',
  'Optional limits: the test is approved when every limit filled in is met. Empty fields are not checked.':
    'Limites opcionais: o teste é aprovado quando todos os limites preenchidos são cumpridos. Campos vazios não são verificados.',
  'Typical time (p50)': 'Tempo típico (p50)',
  'Time of 95% (p95)': 'Tempo de 95% (p95)',
  'Time of 99% (p99)': 'Tempo de 99% (p99)',
  'Variation (jitter)': 'Variação (jitter)',
  'Half of the answers arrive within this time.': 'Metade das respostas chega dentro deste tempo.',
  '95% of the answers arrive within this time.': '95% das respostas chegam dentro deste tempo.',
  '99% of the answers arrive within this time.': '99% das respostas chegam dentro deste tempo.',
  'Mean difference between one answer time and the next.': 'Diferença média entre o tempo de uma resposta e o da seguinte.',
  'Share of failed answers.': 'Parcela de respostas com falha.',
  'Requests per second': 'Requisições por segundo',
  'Minimum throughput expected.': 'Vazão mínima esperada.',

  // scenarios
  'The APIs that can be tested: URL, body, authentication and checks.':
    'As APIs que podem ser testadas: URL, corpo, autenticação e verificações.',
  '{n} scenarios': '{n} cenários',
  Actions: 'Ações',
  Execute: 'Executar',
  'Run a test with this scenario': 'Executar um teste com este cenário',
  'More actions': 'Mais ações',
  'Send one request (probe)': 'Enviar uma requisição (sonda)',
  'Export (JSON)': 'Exportar (JSON)',
  'Username and password': 'Usuário e senha',
  'Request body': 'Corpo da requisição',
  'Response checks': 'Verificações da resposta',
  'Remove header': 'Remover cabeçalho',
  'Timeout (seconds)': 'Tempo limite (segundos)',
  'With several bodies, each request sends one': 'Com vários corpos, cada requisição envia um',
  'Remove body': 'Remover corpo',
  'Add body': 'Adicionar corpo',
  'Write them in the body; each request replaces them with a new value:':
    'Escreva-os no corpo; cada requisição os troca por um valor novo:',
  'a sequential number (1, 2, 3…)': 'um número sequencial (1, 2, 3…)',
  'a new unique id (UUID)': 'um identificador único novo (UUID)',
  'the number of the simultaneous user sending it': 'o número do usuário simultâneo que envia',
  'the current date and time': 'a data e hora atuais',
  'a random whole number between the two values': 'um número inteiro aleatório entre os dois valores',
  'Response validation rules': 'Regras de validação da resposta',
  'A field of the JSON answer and the value it must have; a request that breaks a rule counts as an error.':
    'Um campo da resposta JSON e o valor que ele deve ter; uma requisição que quebra uma regra conta como erro.',
  'Remove rule': 'Remover regra',
  'Add rule': 'Adicionar regra',
  'The Kibana console where the server logs of this API are read after a test.':
    'O console Kibana onde os logs do servidor desta API são lidos depois de um teste.',
  'Log filter': 'Filtro de log',
  'Which server log documents belong to this API (Kibana search syntax).':
    'Quais documentos de log do servidor pertencem a esta API (sintaxe de busca do Kibana).',
  'Request file': 'Arquivo de requisições',

  // plans
  'A plan is a list of tests run one after the other (APIs, users, durations and pass criteria).':
    'Um plano é uma lista de testes executados um após o outro (APIs, usuários, durações e critérios de aprovação).',
  'Run every test of the plan': 'Executar todos os testes do plano',
  'Plan (JSON)': 'Plano (JSON)',
  'How it works': 'Como funciona',
  'A plan is a list of tests ("entries") that run one after the other. Each entry tests one API, a mix of APIs or a URL written in the plan itself.':
    'Um plano é uma lista de testes ("entries") que rodam um após o outro. Cada entrada testa uma API, uma mistura de APIs ou uma URL escrita no próprio plano.',
  '"defaults" holds the options shared by every entry; an entry can change any of them for itself.':
    '"defaults" guarda as opções comuns a todas as entradas; cada entrada pode mudar qualquer uma delas só para si.',
  'Main options': 'Principais opções',
  'Durations are written like 30s, 2m or 1m30s.': 'Durações são escritas como 30s, 2m ou 1m30s.',
  'Passwords and tokens never go in the plan: an inline URL reads them with ${env:NAME} when run from the command line.':
    'Senhas e tokens nunca vão no plano: uma URL escrita no plano os lê com ${env:NOME} quando executada pela linha de comando.',
  'Load the example': 'Carregar o exemplo',
  'Full reference (JSON Schema)': 'Referência completa (JSON Schema)',
  'one registered API': 'uma API cadastrada',
  'a mix of APIs, each with a weight (its share of the requests)':
    'uma mistura de APIs, cada uma com um peso (sua parcela das requisições)',
  'a URL written in the plan (method, URL, body)': 'uma URL escrita no plano (método, URL, corpo)',
  'simultaneous users of each step, e.g. [10, 20, 50]': 'usuários simultâneos de cada etapa, ex.: [10, 20, 50]',
  'how long each step lasts': 'quanto tempo dura cada etapa',
  'or: how many requests each step sends': 'ou: quantas requisições cada etapa envia',
  'time to bring the users of a step in, gradually': 'tempo para colocar os usuários da etapa, aos poucos',
  '"load" (users back to back) or "latency" (one request per interval)':
    '"load" (usuários sem pausa) ou "latency" (uma requisição por intervalo)',
  'pass criteria: p50, p95, p99, jitter, errorRate (0.02 = 2%), minRps':
    'critérios de aprovação: p50, p95, p99, jitter, errorRate (0.02 = 2%), minRps',
  'stop the step when the errors pass this share (0.5 = 50%)': 'para a etapa quando os erros passam desta parcela (0.5 = 50%)',
  'name shown in the list of runs': 'nome exibido na lista de execuções',

  // probe
  'Quick test (1 request)': 'Teste rápido (1 requisição)',
  'Quick test ({n} requests)': 'Teste rápido ({n} requisições)',
  to: 'para',
  'Body truncated at 64 KB': 'Corpo truncado em 64 KB',
  default: 'padrão',
  'One field per line; the report counts each value (e.g. approved, denied).':
    'Um campo por linha; o relatório conta cada valor (ex.: approved, denied).',
}

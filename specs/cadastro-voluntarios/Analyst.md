# Analyst: Cadastro central de voluntários

> Fase 1: definição do problema. Precisa ser aprovado antes da Fase 2.
> Entrada: [Briefing.DNP.md](Briefing.DNP.md) (Liz) e os documentos do Drive listados nele, lidos em 2026-10-09
> com a service account de leitura. Nenhum dado pessoal real foi copiado para este spec. Exemplos de
> valores são opções do formulário, não respostas.

## Objetivo

**Escopo:** Complex

Hoje o cadastro de voluntários do JASSG vive em uma planilha de respostas de Google Form mantida pela
**Secretaria (Governança)**, a Erika. Cada resposta vira à mão um Termo de Voluntariado (merge pelo
add-on AutoCrat, rodado manualmente), assinado depois por DocuSign ou em papel. O acompanhamento de
quem está em qual etapa e de quem é voluntário ativo em qual pilar não tem lugar próprio. Fica
espalhado entre a planilha, as colunas do AutoCrat e a memória da Secretaria.

Esta feature cria no e-vinha o **módulo Voluntários**: o registro central de quem é voluntário do
JASSG, ligado ao catálogo de Pessoas (`AD-039`). Ele recebe as inscrições feitas pelo Google Form e
acompanha cada voluntário pelas três etapas do fluxo da Erika: inscrição, termo e integração.

Necessidade atendida: a **Secretaria** precisa saber, sem montar isso à mão, quem se inscreveu, em
que etapa cada pessoa está, qual é o pilar principal de cada uma e quem já está ativo.

Por que **Complex** e não Large:
- **Domínio novo.** Não há módulo de voluntários, a chave de papel é nova e as regras de negócio
  ainda não existem (`docs/business-rules/` não tem arquivo para isso).
- **Padrão novo.** Seria a primeira vez que o **servidor em execução** (não o importador de linha de
  comando) lê uma planilha Google viva. Isso tem efeito sobre a credencial de cada ambiente e sobre
  qual planilha o ambiente `test` lê.
- **Dado pessoal sensível.** O formulário coleta endereço, contato de emergência, restrição de saúde
  e se a pessoa é menor de idade. É dado sob PIPEDA, e a própria política do JASSG (POL-GOV-003 §14 e
  §23) restringe o acesso a "pessoas autorizadas".
- **Primeiro módulo liderado por outra pessoa.** A dona das regras é a Erika, não a Liz. A Liz
  aprova o spec, e a Erika revisa as regras `BR-VOL` antes da Fase 2 (Q7). Três decisões ficaram
  com ela (ver §Pendente da Erika).

## Contexto levantado (fonte: Drive, 2026-10-09)

**Fluxo de voluntário** (plano geral, "JASSG Fluxo de cadastro de voluntarios e membros"):
1. **Orientação e inscrição.** Quem orienta um interessado manda a pessoa preencher o formulário de
   cadastro. O plano diz "no nosso website", mas o link é o Google Form.
2. **Termo e documentos.** A Secretaria analisa a inscrição e redige o Termo de Voluntariado. O termo
   é assinado pelo voluntário e pelo **diretor do pilar principal**. A Secretaria manda um e-mail
   padrão com o link de assinatura, a Política de Voluntariado e o Manual do Voluntário.
3. **Formalização e integração.** Com o termo assinado pelas duas partes, o diretor do pilar faz a
   integração da pessoa no pilar e na equipe. Pelo e-mail padrão: orientação de segurança presencial,
   mentor e início da trilha VW1 ("Learning & Serving"). Pelo termo: depois vem a trilha VW2
   ("Independent & Coordinated").

**Formulário** ("2026_JASSG Volunteer Application Form (EN-PT)", bilíngue). Perguntas, todas
obrigatórias:

| Nº | Pergunta (resumida) | Tipo |
|---|---|---|
| 01 | Nome completo (conforme documento de identidade) | texto |
| 02A / 02B | Endereço completo / CEP (postal code). A 02B é recente: quase nenhuma resposta antiga tem esse campo | texto |
| 03 | E-mail (que não seja o @jassg.ca) | texto |
| 04 | Telefone | texto |
| 05–07 | Contato de emergência: nome, telefone, relação com a pessoa | texto |
| 08 | Melhor forma de contato: Text-SMS, Text-WhatsApp, Phone call, E-mail | escolha única |
| 09 | Tem 18 anos ou mais? (se não, exige assinatura de pai, mãe ou responsável) | Sim/Não |
| 10 | Disponibilidade: 10 opções de dia e horário, mais "Remoto - Híbrido" e "Eventos de arrecadação no verão" | múltipla |
| 11 | "Pilar **principal**", mas o campo é de **caixas de seleção**, então aceita mais de um | múltipla |
| 12 | Conforto por idioma (PT e EN): para voluntariar / para estudar e ler / só tarefas básicas / não me sinto confortável | grade |
| 13 | Termos gerais (sem remuneração, confidencialidade, isenção de responsabilidade, etc.): "I agree" | aceite |
| 14 | Autorização de uso de imagem: SIM/NÃO | consentimento |
| 15 | Consentimento de comunicação eletrônica (lei CASL): SIM/NÃO. Pergunta recente, quase nenhuma resposta antiga tem esse campo | consentimento |
| 16 | Restrição de saúde | texto livre |
| 17–18 | Assinatura (nome digitado) e data | texto/data |
| 19 | Confirmação final da isenção de responsabilidade: "I agree" | aceite |

**Os 5 pilares**, conforme a pergunta 11 e o termo FORM-VOL-001A:

| Pilar (PT) | Pilar (EN) | Áreas |
|---|---|---|
| Governança | Governance (& Administration) | Secretaria, Tesouraria, Comunicação |
| Estudos doutrinários | Doctrinal Studies | Evangelização infanto-juvenil, estudos para adultos, Biblioteca & Livraria |
| Assistência e Suporte Espiritual | Spiritual Support (Care) & Assistance | Atendimento fraterno, assistência espiritual, fluidoterapia |
| Gestão patrimonial | Stewardship & Hospitality | Manutenção & zeladoria, serviço de alimentação, eventos |
| Impacto Social e Desenvolvimento Comunitário | Social Outreach & Growth (no termo: Community Growth & Synergy) | Parcerias, desenvolvimento comunitário, impacto social |

**A planilha de respostas** ("2026_JASSG Volunteer Agreement & Application (EN-PT) (Responses)") é a
deste formulário: as perguntas batem uma a uma, o que confirma o palpite do briefing. Ela tem dezenas
de respostas, a mais antiga de 2026-03. Além das perguntas do form, tem:
- **colunas que não estão no form atual**: um contador ("Qty"), "16. Como você quer assinar o termo"
  (papel ou DocuSign; a pergunta saiu do form, mas as respostas antigas ficaram) e
  "20. Pillar Director" (o diretor do pilar, preenchido em todas as linhas);
- **dezenas de colunas geradas pelo AutoCrat** (ID, URL e status de cada documento gerado, em várias
  rodadas de template), além de uma **aba oculta** "DO NOT DELETE - AutoCrat Job Settings".

**Outros pontos:** a assinatura acontece no DocuSign (conta nonprofit, segundo o ROADMAP) ou em papel.
O documento assinado tem valor legal em inglês (Ontário). O e-vinha não guarda o termo.

## Escopo

**Incluído:**
- Um **módulo Voluntários** no e-vinha, com papel próprio no mapa `roles`
  (`roles.voluntarios: "secretario"`, Q2) e uma entrada no menu.
- A **entrada de inscrições a partir do Google Form**: a Secretaria aciona no módulo a leitura da
  planilha, sob demanda, e concilia as respostas novas (Q1).
- A **criação manual de ficha** para quem já atua sem ter preenchido o form (Q8).
- A **conciliação de cada inscrição com o catálogo de Pessoas**: ligar a uma `Pessoa` existente ou
  criar uma nova. Todo voluntário referencia exatamente uma `Pessoa`, como o Membro (`BR-MBR-001`).
- O **acompanhamento da etapa** de cada voluntário (ciclo de status em Q4), com data de cada
  transição e auditoria.
- O **registro do pilar principal** e dos demais pilares em que a pessoa apoia.
- A **listagem e o detalhe** de voluntários, com filtro por etapa e por pilar.
- A **restrição de visibilidade** dos campos sensíveis que o e-vinha guardar (quais campos, em Q3).
- Documentação: um arquivo novo em `docs/business-rules/voluntarios.md` (prefixo `BR-VOL`), uma
  persona nova em `docs/user-personas.md` e o ajuste de `controle-de-acesso.md` (ver
  [Delta.md](Delta.md)).

**Excluído (não-objetivos):**
- **Formulário público no e-vinha.** O e-vinha continua fechado ao público. A inscrição continua no
  Google Form da Erika.
- **Escrever na planilha ou no Form.** O e-vinha só lê. Nada volta para o Drive: nem status, nem
  marcação de "já importado".
- *(a definir após a pesquisa, Q5)* **Integração com DocuSign.** O JASSG tem conta nonprofit, e a
  Liz pediu uma pesquisa da documentação (`tool-research`, despachada em separado) para ver o que dá
  para integrar: envio, status ou recebimento do termo assinado. Até o resultado chegar, este spec
  assume o registro **manual** de "termo enviado" e "termo assinado". Se a pesquisa mostrar uma
  integração viável e a Liz quiser trazê-la, ela entra como ampliação explícita de escopo, revisada
  aqui antes da Fase 2, ou como fatia própria.
- **Gerar o termo.** O AutoCrat da Erika continua fazendo isso.
- **Enviar e-mail** (o e-mail padrão de boas-vindas). O e-vinha não manda e-mail hoje, e isso fica
  assim.
- **Guardar o termo assinado** ou qualquer arquivo.
- **Fluxo de membership**, que está no mesmo plano geral e tem form próprio. O ROADMAP (Membros)
  já tem um item para o form de Membros.
- **Escala ou agenda de voluntários por evento.** A disponibilidade é registrada, mas não vira escala.
- **Trilha VW1/VW2, mentor e treinamentos.** Ficam para uma fatia futura, se a Erika quiser.
- **Verificação de antecedentes** (Vulnerable Sector Check, POL-GOV-003 §7).
- **Ligar o cadastro de voluntário aos papéis de acesso** (por exemplo, exigir termo assinado para
  ganhar `roles.almoco`). Os dois ficam independentes: o painel de gestão não mostra nem exige nada
  do cadastro de voluntário (Q6).
- **Registrar o diretor do pilar na ficha.** O pilar basta, e o diretor se deduz dele (Q9). A coluna
  "Pillar Director" da planilha não é trazida.
- **Desligamento disciplinar com fluxo próprio** (POL-GOV-003 §24). Nesta fatia, "encerrado" é só um
  status, com motivo em texto livre.

## Comportamento

> Itens marcados *(pendente da Erika: Qn)* dependem de uma decisão dela (§Pendente da Erika). O
> texto descreve a interpretação proposta, que vale como padrão se ela não mudar nada.

**Entrada das inscrições** (Q1 e Q8 decididas)
- Quando a Secretaria pede para trazer as respostas novas, o sistema deve ler a planilha de respostas
  e mostrar as **respostas ainda não trazidas** como inscrições pendentes de conciliação.
- Quando uma resposta já foi trazida antes, ler a planilha de novo não deve gerar uma segunda
  inscrição para ela.
- Quando a planilha não tem as colunas esperadas (pergunta renomeada, removida ou reordenada no
  form), o sistema deve recusar a leitura com uma mensagem em pt-BR que diga qual coluna faltou, e
  não deve trazer nada pela metade.
- Quando a planilha não está acessível (permissão retirada, sem rede, ID errado), o sistema deve
  mostrar um erro em pt-BR que diferencie "sem permissão" de "indisponível". Nada é gravado.
- As colunas do AutoCrat, a aba oculta de configuração e as colunas que não estão no form atual
  ("Qty", "Como você quer assinar o termo", "Pillar Director") não devem ser trazidas como dado do
  voluntário.
- As respostas que já estão na planilha hoje entram pelo mesmo caminho das novas: na primeira
  leitura, todas aparecem como pendentes de conciliação (Q8).
- Quando um voluntário nunca preencheu o form, a Secretaria deve poder criar a ficha à mão a partir
  de uma `Pessoa`, sem resposta de origem. A ficha manual segue as mesmas regras da conciliada (Q8).
- Quais campos da resposta passam para a ficha *(pendente da Erika: Q3)*.

**Conciliação com Pessoas**
- Quando a Secretaria abre uma inscrição pendente, o sistema deve sugerir `Pessoa`s do catálogo que
  possam ser a mesma pessoa, buscando por nome e por telefone. É a mesma busca que os outros módulos
  já usam (`BR-ACL-018`).
- Quando a Secretaria confirma uma `Pessoa` existente, a inscrição vira voluntário ligado a ela.
  O nome e o contato da `Pessoa` não mudam sem uma ação explícita.
- Quando nenhuma `Pessoa` corresponde, a Secretaria deve poder criar uma nova a partir dos dados da
  resposta (nome e telefone), pelo mesmo caminho de criação do catálogo.
- Quando a `Pessoa` escolhida já é voluntária, o sistema deve recusar uma segunda ficha. No máximo um
  voluntário por `Pessoa`, como `BR-MBR-001`.
- Quando a Secretaria descarta uma inscrição (teste, duplicata, spam), ela sai da lista de pendentes
  e não volta em leituras futuras. O descarte é auditado.

**Ciclo de status** *(pendente da Erika: Q4)*. Proposta abaixo; se ela escolher outro ciclo, esta
seção é reescrita antes da Fase 2.
- O voluntário passa por: **inscrito** (conciliado) → **termo enviado** → **termo assinado** →
  **ativo** (integrado ao pilar). A qualquer momento pode ir para **encerrado** (desistência,
  desligamento ou inatividade, com motivo em texto livre).
- Quando a Secretaria muda o status, o sistema deve registrar a data da transição e quem a fez, na
  mesma operação do audit (`AD-002`).
- Quando alguém tenta pular etapas (por exemplo, de "inscrito" direto para "ativo"), o sistema deve
  permitir, porque o termo em papel e a regularização de quem já atua não passam pelas etapas do
  meio. A ficha guarda só as datas das etapas efetivamente registradas.
- Quando um voluntário encerrado volta, a Secretaria deve poder reabri-lo (de "encerrado" para
  "inscrito" ou para outra etapa) sem criar uma ficha nova. O histórico anterior fica.

**Pilares**
- Todo voluntário tem **exatamente um pilar principal**, dentre os 5, e zero ou mais pilares de apoio.
- Quando a resposta marca mais de um pilar na pergunta 11, a Secretaria escolhe o principal na
  conciliação. Os demais viram pilares de apoio.
- Quando a resposta não marca nenhum pilar (respostas antigas têm isso), o voluntário fica sem pilar
  principal até a Secretaria definir. O sistema não deve inventar um padrão.

**Consulta**
- Quando a Secretaria abre o módulo, vê a lista de voluntários com nome, contato, pilar principal,
  status e data da última transição, com filtro por status e por pilar.
- Quando abre o detalhe, vê os dados da inscrição que o e-vinha guarda *(pendente da Erika: Q3)*,
  o histórico de status e os pilares.
- O diretor responsável não aparece na ficha. Ele é deduzido do pilar principal fora do sistema (Q9).
- Quando a Secretaria edita pilares, disponibilidade, idiomas ou consentimentos, o sistema grava com
  audit. A resposta original na planilha não muda.

## Regras e restrições

- O ator vem sempre do `pessoas.Principal` do middleware (`uid → pessoaId → pessoas/{id}.roles`),
  nunca do corpo da requisição. A autoria das transições é `pr.PessoaID`.
- A permissão é checada antes de qualquer I/O, no Firestore e na planilha. Ler a planilha também é
  uma operação restrita ao papel.
- Toda mutação (conciliação, descarte, mudança de status, edição) grava o audit na mesma operação
  atômica (`AD-002`).
- **O e-vinha só lê a planilha.** O escopo de leitura é somente leitura e explícito, como já é a regra
  do pacote genérico (`AD-059`).
- **Dado pessoal:** a ficha só é servida a quem tem `roles.voluntarios`. Se a Erika escolher guardar
  campos sensíveis *(pendente da Erika: Q3)*, eles são filtrados **no servidor**, em
  toda resposta que exponha a ficha, inclusive em endpoints de fora do módulo. O frontend nunca
  recebe o que o papel não pode ver. É o mesmo princípio do `BR-MBR-009`.
- A planilha de cada ambiente é **configuração do ambiente**, não constante no código. O ambiente
  `test` lê uma **cópia da planilha com dados fictícios**, com a mesma estrutura de colunas. Nunca
  lê a planilha real (Q10). Manter essa cópia alinhada quando a Erika mudar o form faz parte da
  operação do módulo.
- A identidade exibida (nome e contato) vem da `Pessoa` canônica, seguindo a cadeia de mesclagem
  (`AD-047`). A mesclagem de duas `Pessoa`s que são as duas voluntárias precisa de uma regra de
  consolidação, análoga à do Membro (`BR-MBR-011`). Essa regra fica a cargo do Architect, que deve
  tratá-la explicitamente e não pode deixá-la de fora.
- Strings de UI e erros da API em pt-BR. Os rótulos de pilar são exibidos em pt-BR. O conteúdo do form
  pode vir bilíngue, mas a UI mostra a parte em português quando houver.
- Datas: ISO-8601 no wire e `dd/MM/yyyy` na UI. O carimbo de data da resposta do Form vem no fuso de
  Toronto.
- **Dispositivo** *(pendente da Erika: Q11)*. Proposta: mobile-first com uso confortável em
  computador, como o Secretário de Membros (`docs/user-personas.md`), e a conciliação funcionando no
  celular.
- **O cadastro de voluntário não concede nem condiciona acesso** (Q6). Ter ficha, em qualquer
  status, não altera `roles`, e conceder papel não exige ficha.

## Edge cases

| Cenário | Comportamento esperado |
|----------|------------------------|
| A mesma pessoa preencheu o form duas vezes | As duas respostas aparecem como pendentes. Na conciliação, a segunda bate com a `Pessoa` que já é voluntária, e a Secretaria descarta a duplicata ou atualiza a ficha existente. Nunca há duas fichas. |
| A resposta foi editada no Form depois de trazida | A ficha **não** muda sozinha. A resposta já trazida não volta como pendente. Atualizar é edição manual da Secretaria. |
| Uma linha foi apagada da planilha depois de trazida | A ficha continua no e-vinha. Apagar na fonte não apaga o voluntário. |
| A resposta não tem e-mail (há linha assim) | A inscrição é trazida. E-mail é dado opcional da ficha. |
| Menor de 18 anos | A ficha marca que é menor. A Secretaria vê o aviso de que o termo exige assinatura de responsável. O sistema não bloqueia o cadastro. |
| Pilar marcado em texto que não bate com nenhum dos 5 (o form mudou de texto) | O pilar não reconhecido não é descartado em silêncio. A conciliação mostra o texto original e pede que a Secretaria escolha. |
| Respostas antigas sem as perguntas recentes (02B CEP, 15 CASL) | O campo fica "não informado", nunca "NÃO". |
| A planilha está sendo editada durante a leitura | Risco aceito, como no `AD-058`: o e-vinha lê o que estiver lá. A deduplicação garante que reler não duplica. |
| A `Pessoa` da ficha é mesclada com outra | A ficha segue a cadeia (`AD-047`). Se as duas eram voluntárias, aplica-se a regra de consolidação (a definir na Fase 2). |
| A Secretaria descarta uma inscrição por engano | O descarte pode ser desfeito: a inscrição volta a pendente, com audit. Proposta padrão da Fase 1; a Erika pode mudar na revisão das `BR-VOL`. |
| Voluntário que já atua e nunca preencheu o form | A Secretaria cria a ficha à mão, a partir de uma `Pessoa`, sem resposta de origem (Q8). |
| Ficha manual criada e depois a pessoa preenche o form | A resposta aparece como pendente. Na conciliação, bate com a `Pessoa` que já tem ficha, e a Secretaria descarta a resposta ou usa os dados dela para atualizar a ficha. Nunca há duas fichas. |
| A Erika renomeia a planilha ou troca o form (form de 2027) | A planilha é configuração. Trocar é mudar a configuração, e as fichas existentes não são afetadas. |
| Duas pessoas da Secretaria conciliam a mesma resposta ao mesmo tempo | Só uma conciliação vale. A segunda recebe um erro claro, sem ficha duplicada. |

## Questões resolvidas

| Pergunta | Resposta |
|----------|----------|
| A planilha do formulário é mesmo a do formulário de voluntário? | **Sim.** O form linkado no plano geral (`<link do formulário de voluntário>`) tem as mesmas perguntas, com a mesma numeração dos cabeçalhos da planilha. |
| O e-vinha ganha formulário público? | **Não.** Princípio do briefing: a entrada continua no Google Form. |
| É preciso migrar dados de produção? | **Não.** O sistema está antes do lançamento, com banco limpo (memória `project_lancamento_banco_limpo`). O módulo nasce sem legado. |
| Ler Google Sheets: reaproveitar o que já existe ou criar algo novo? | Reaproveitar o pacote genérico `internal/googlesheets` (`AD-059`, criado justamente porque "módulos futuros terão suas próprias planilhas"). Como ele chega ao servidor é decisão da Fase 2. |
| O voluntário referencia o catálogo de Pessoas? | **Sim.** É o padrão de todo módulo desde `AD-039`/`AD-040`. |
| O fluxo de membership entra? | **Não.** Tem form próprio e item próprio no ROADMAP. |
| O link `<link do formulário de conduta>` do Manual é relevante? | **Não.** É o formulário de denúncia de conduta inadequada. |
| Q1: como as respostas chegam ao e-vinha? | **Botão no módulo.** O servidor lê a planilha sob demanda, quando a Secretaria pede, e a Secretaria concilia as respostas novas. Sem importador de linha de comando, sem push automático. (Liz, 2026-10-09) |
| Q2: papel do módulo? | **`roles.voluntarios: "secretario"`**, um valor só. Sem papel de leitura e sem papel de diretor nesta fatia. (Liz) |
| Q6: cadastro de voluntário e papéis de acesso? | **Independentes.** Um não lê o outro. (Liz) |
| Q7: quem aprova? | **A Liz aprova o spec. A Erika revisa as regras `BR-VOL` antes da Fase 2.** (Liz) |
| Q8: respostas que já estão na planilha? | **Mesmo fluxo de conciliação das novas, mais a criação de ficha manual** para quem não preencheu o form. (Liz) |
| Q9: coluna "Pillar Director"? | **Só o pilar basta.** O diretor se deduz do pilar, e a coluna não é trazida. (Liz) |
| Q10: que planilha o `test` lê? | **Uma cópia com dados fictícios**, nunca a real. (Liz) |
| A1: frase cortada "Há interesse em dar" no ROADMAP | **Descartada.** A Liz não lembra do que se tratava. (Liz) |
| A2: disponibilidade e idiomas | **Só registro por ora** (Liz). Vai para a Erika como pendência (§Pendente da Erika). |

## Pendente da Erika

A Liz leva estas decisões à Erika. Nenhuma bloqueia a revisão deste spec. Todas precisam de resposta
**antes da Fase 2**, junto com a revisão das regras `BR-VOL` (Q7). Até lá, vale a opção (a) de cada
uma como interpretação de trabalho.

- **Q3: quais dados da resposta o e-vinha guarda?**
  - (a) Só o operacional: nome, e-mail, telefone, melhor forma de contato, se é menor de idade,
    disponibilidade, pilares, idiomas, consentimentos (imagem e comunicação eletrônica) e data da
    resposta. Endereço, contato de emergência e restrição de saúde ficam só na planilha e no termo.
  - (b) Tudo, com os campos sensíveis (endereço, contato de emergência, saúde) visíveis só à
    Secretaria. Hoje, com um papel só (Q2), isso equivale a guardar tudo para quem tem o papel.
  - (c) O mínimo: nome, contato, pilar e status.
  - Para a Erika pesar: a POL-GOV-003 §14 e §23 limita o acesso a registros de voluntário a "pessoas
    autorizadas". Cada campo copiado para o e-vinha é mais um lugar onde esse dado vive.
- **Q4: ciclo de status do voluntário.**
  - (a) inscrito → termo enviado → termo assinado → ativo, mais "encerrado" com motivo, permitindo
    pular etapas e reabrir (é o proposto em §Comportamento).
  - (b) Mais simples: pendente / ativo / inativo.
  - (c) Outro, descrito por ela. Por exemplo, incluir as trilhas VW1/VW2 ou a orientação de
    segurança como etapas.
- **Q11: dispositivo da Secretaria.**
  - (a) Mobile-first, confortável no computador, como o Secretário de Membros.
  - (b) Desktop, como Caixa e Recepção.
- **A2: para que servem a disponibilidade e os idiomas na ficha?**
  - (a) **Só registro**: aparecem no detalhe e a Secretaria pode editá-los. É o padrão vigente,
    decidido pela Liz por ora.
  - (b) Uso previsto já nesta fatia: por exemplo, filtrar voluntários por disponibilidade ou idioma
    para montar escala.
  - (c) Outro uso, descrito por ela.

## A definir após pesquisa externa

- **Q5: DocuSign. A decidir pela Liz depois de confirmar o plano da conta.** Até lá, o registro do
  termo é manual (§Escopo, Excluído). O resumo abaixo é **insumo**, não decisão de escopo. Fonte:
  pesquisa `tool-research` despachada por main em 2026-10-09.
  - **Ponto crítico: o plano.** Segundo a página oficial de planos, a API **não está incluída** em
    Personal nem em Standard e **está incluída** só em Business Pro. Fora disso, a alternativa seria
    um plano Developer pago, de cerca de CA$792/ano, provavelmente sem desconto nonprofit. **O plano
    atual da conta nonprofit do JASSG é desconhecido.**
  - **Tecnicamente viável:** autenticação JWT Grant com um usuário de serviço (consentimento único);
    envelope criado a partir de template; status por webhook (`eventNotification` por envelope, que
    exige HTTPS público e validação HMAC, porque polling é desencorajado); PDF assinado por
    `getDocument` (combinado e com certificado).
  - **Riscos:**
    - um **endpoint público de webhook** num sistema que hoje é todo fechado atrás do login;
    - limite de **100 envelopes por usuário por ano** no Business Pro, com excedente pago. Para
      dimensionar: a planilha de 2026 tinha menos de 30 respostas em 2026-10;
    - **dado pessoal na DocuSign** (região de armazenamento, retenção, PIPEDA; a pesquisa citou
      também a LGPD, que precisa ser confirmada como aplicável);
    - chave RSA e segredo HMAC para gerir.
  - **Confiabilidade:** várias páginas de `developers.docusign.com` não puderam ser lidas (dependem de
    JavaScript). Parte dos fatos acima vem de resultados de busca e **precisa de confirmação**.
  - **A confirmar com a conta real:** preço do envelope excedente, volume anual de termos, região e
    retenção dos dados, elegibilidade a preço nonprofit.
  - **Plano atual, confirmado pela Liz em 2026-10-09:** **eSignature Standard**, 1 licença de usuário,
    100 envios por ano, CA$396/ano. Pelos números informados (277,20 = 70% de 396), não há desconto
    nonprofit aparente. Pela página oficial de preços nonprofit, **esse plano não inclui API**, que só
    vem no Business Pro. Integrar exigiria **trocar de plano** ou **pagar um plano Developer**.
  - **Opções para a Liz** (Q5 continua aberta):
    - (a) **[recomendado]** registro manual nesta fatia;
    - (b) ampliar o escopo e trocar de plano;
    - (c) descartar a integração.

## Questões em aberto (Liz)

- Aprovar este `Analyst.md` (ou pedir correções).
- Q5 (DocuSign), depois de confirmar o plano da conta: manual nesta fatia com integração como fatia
  própria, ampliar este escopo ou descartar a integração.

## Baseline git

Registrado no início da Fase 1. Não atualizar depois.

- **Branch:** `spec/cadastro-voluntarios` (o worktree veio como `worktree-agent-a9d7f86882232edb8` e
  foi renomeado antes de qualquer mudança; criado a partir de `develop`)
- **HEAD:** `21638c66d291656d697a37ded1341739c9c95551` (igual a `develop` e `origin/develop`)
- **Upstream:** nenhum
- **Estado de sync:** sem upstream (a base `develop` estava em sync com `origin/develop`)
- **Working tree:** limpa

## Checklist do Analyst

- [x] Objetivo amarrado a um papel e uma necessidade específica (Secretaria / acompanhar inscrições e etapas)
- [x] Fronteiras de escopo explícitas: o que entra e o que fica fora
- [ ] Todas as ambiguidades resolvidas. **Parcial:** Q1, Q2, Q6–Q10 e A1 decididas pela Liz; Q3,
      Q4, Q11 e A2 pendentes da Erika (antes da Fase 2), com padrão vigente; Q5 aguarda a Liz
      confirmar o plano do DocuSign
- [x] Comportamento declarativo, não prescritivo
- [x] Edge cases identificados
- [x] Não-objetivos previnem scope creep
- [ ] Decisão mobile vs desktop registrada. Proposta feita, pendente da Erika (Q11)

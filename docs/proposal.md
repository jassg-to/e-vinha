## Por que

O Centro Espírita JASSG não possui uma ferramenta digital dedicada ao gerenciamento de suas atividades voluntárias, o que gera sobrecarga de coordenação manual para agendamentos, frequência e controle de arrecadação. Este sistema oferece uma plataforma organizada, mobile-first, para que membros se auto-atendam e coordenadores acompanhem o estado das atividades em um só lugar.

## O que muda

- Introduzir uma aplicação web (SvelteKit SPA, mobile-first) com API Go+Chi e Firebase para autenticação e persistência de dados
- Adicionar módulo **Atendimento Fraterno**: agendamento de atendimentos e acompanhamento de casos de assistência fraternal
- Adicionar módulo **Almoço Fraterno**: reservas de lugares e controle de caixa para a feijoada mensal de arrecadação
- Proteger todos os acessos via Google OAuth (Firebase Authentication)

## Capacidades

### Novas Capacidades

- `auth`: Login com Google via Firebase Authentication; gerenciamento de sessão e proteção de rotas no SPA; tela de espera para novos usuários; auto-refresh via Firestore listener; bootstrap automático do primeiro admin
- `admin`: Painel de administração de usuários — listagem, atribuição de módulos/papéis, promoção de admins e delegadores; primeiro usuário registrado torna-se admin automaticamente
- `atendimento-fraterno`: Agendamento de atendimentos fraternos (data/horário, atendido, notas) e acompanhamento por caso; papel de atendente com privilégios adicionais
- `almoco-fraterno`: Gerenciamento de reservas para a feijoada mensal e livro-caixa simples (entradas/saídas, saldo)

### Capacidades Modificadas

<!-- Sem capacidades existentes — este é um projeto do zero -->

## Impacto

- Novo projeto: SvelteKit SPA (`frontend/`) + API Go+Chi (`backend/`) + projeto Firebase (Firestore + Authentication)
- A tela de consentimento do Google OAuth e o projeto Firebase devem ser configurados antes que a autenticação funcione
- Nenhum código existente é modificado; todas as alterações são aditivas

# シーケンス図

## 目次

- [1. 退会](#1-退会)
  - [1.1. 退会する](#11-退会する)

## 1. 退会

アクター: 利用者

### 1.1. 退会する

```mermaid
sequenceDiagram
  actor p0 as 利用者
  participant p1 as サーバー
  p0->>p1: 退会する
  p1-->>p0: 退会完了
```

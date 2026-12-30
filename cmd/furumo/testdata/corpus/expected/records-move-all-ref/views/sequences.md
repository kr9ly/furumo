# シーケンス図

## 目次

- [1. 削除する](#1-削除する)
  - [1.1. 操作: 削除する](#11-操作-削除する)
    - [1.1.1. 削除済み](#111-削除済み)
    - [1.1.2. 削除する](#112-削除する)

## 1. 削除する

アクター: 利用者

### 1.1. 操作: 削除する

#### 1.1.1. 削除済み

```mermaid
sequenceDiagram
  actor p0 as 利用者
  participant p1 as サーバー
  p0->>p1: 削除する
  Note over p1: 「消す届け先」が存在しない
  p1-->>p0: 削除済み
```

#### 1.1.2. 削除する

```mermaid
sequenceDiagram
  actor p0 as 利用者
  participant p1 as サーバー
  p0->>p1: 削除する
  Note over p1: 「消す届け先」が存在する
  p1-->>p0: 削除完了
```

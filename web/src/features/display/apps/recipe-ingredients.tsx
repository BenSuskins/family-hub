"use client";

import { useRef, useState } from "react";
import { Typography } from "@/components/typography";
import {
  displayRequest,
  sendDisplayChange,
} from "@/features/display/api/display-api";
import type { DisplayShoppingItem } from "@/features/display/model/display-types";
import styles from "./recipe-ingredients.module.css";

export type RecipeShoppingProps = {
  token: string;
  shoppingItems: DisplayShoppingItem[] | null;
  shoppingError: string;
  onShoppingChanged: () => Promise<void>;
};

function alreadyListed(items: DisplayShoppingItem[], ingredient: string) {
  const name = ingredient.trim().toLowerCase();
  return items.some(
    (item) => !item.purchased && item.name.trim().toLowerCase() === name,
  );
}

function canAdd(ingredient: string) {
  const bytes = new TextEncoder().encode(ingredient.trim()).length;
  return bytes > 0 && bytes <= 200;
}

function useIngredientShopping({
  token,
  onShoppingChanged,
}: RecipeShoppingProps) {
  const busy = useRef(false);
  const [pending, setPending] = useState("");
  const [feedback, setFeedback] = useState<{ text: string; error: boolean }>();

  async function add(ingredient: string) {
    if (busy.current || !canAdd(ingredient)) return;
    busy.current = true;
    setPending(ingredient);
    setFeedback(undefined);
    try {
      const items = await displayRequest<DisplayShoppingItem[]>(
        "/api/display/shopping",
        token,
      );
      if (alreadyListed(items, ingredient)) {
        setFeedback({ text: "Already on the shopping list.", error: false });
      } else {
        const response = await sendDisplayChange(
          "POST",
          "/api/display/shopping/items",
          token,
          { name: ingredient.trim() },
        );
        if (!response.ok) throw new Error("Shopping update failed.");
        setFeedback({
          text: `${ingredient} added to the shopping list.`,
          error: false,
        });
      }
    } catch {
      setFeedback({
        text: "Could not confirm the addition. Check the shopping list or try again.",
        error: true,
      });
    } finally {
      await onShoppingChanged().catch(() => undefined);
      busy.current = false;
      setPending("");
    }
  }

  return { pending, feedback, add };
}

export function RecipeIngredients({
  ingredients,
  ...shopping
}: RecipeShoppingProps & { ingredients: string[] }) {
  const [review, setReview] = useState(false);
  const { pending, feedback, add } = useIngredientShopping(shopping);
  const available = shopping.shoppingItems !== null && !shopping.shoppingError;
  return (
    <section className={styles.ingredients}>
      <Typography as="h3" variant="cardTitle">
        Ingredients
      </Typography>
      {!review && (
        <>
          <ul className="recipe-ingredients">
            {ingredients.map((ingredient, index) => (
              <Typography
                as="li"
                variant="detailBody"
                className="recipe-detail-line"
                key={index}
              >
                {ingredient}
              </Typography>
            ))}
          </ul>
          {ingredients.some(canAdd) && (
            <button className={styles.control} onClick={() => setReview(true)}>
              Add ingredients to shopping
            </button>
          )}
        </>
      )}
      {review && (
        <>
          <Typography as="p" variant="body">
            Choose only the ingredients you need. Each is added as written.
          </Typography>
          {!available && (
            <div>
              <Typography as="p" variant="body" role="status">
                Shopping list unavailable.
              </Typography>
              <button
                className={styles.control}
                onClick={() => void shopping.onShoppingChanged()}
              >
                Refresh shopping list
              </button>
            </div>
          )}
          {feedback && (
            <Typography
              as="p"
              variant="body"
              role={feedback.error ? "alert" : "status"}
            >
              {feedback.text}
            </Typography>
          )}
          <ul className={styles.review}>
            {ingredients.map((ingredient, index) => (
              <li key={index}>
                <Typography as="span" variant="detailBody">
                  {ingredient}
                </Typography>
                <IngredientAction
                  ingredient={ingredient}
                  listed={alreadyListed(
                    shopping.shoppingItems ?? [],
                    ingredient,
                  )}
                  available={available}
                  pending={pending}
                  onAdd={() => void add(ingredient)}
                />
              </li>
            ))}
          </ul>
          <button
            className={styles.control}
            disabled={!!pending}
            onClick={() => setReview(false)}
          >
            Done
          </button>
        </>
      )}
    </section>
  );
}

function IngredientAction({
  ingredient,
  listed,
  available,
  pending,
  onAdd,
}: {
  ingredient: string;
  listed: boolean;
  available: boolean;
  pending: string;
  onAdd: () => void;
}) {
  if (listed && available)
    return (
      <Typography as="small" variant="caption">
        On shopping list
      </Typography>
    );
  if (!canAdd(ingredient))
    return (
      <Typography as="small" variant="caption">
        Too long to add as one item
      </Typography>
    );
  return (
    <button
      className={styles.control}
      disabled={!available || !!pending}
      aria-label={`Add ${ingredient} to shopping list`}
      onClick={onAdd}
    >
      {pending === ingredient ? "Adding…" : "Add"}
    </button>
  );
}

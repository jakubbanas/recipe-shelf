# Recipe shelf — Product Definition

## What the product is

Recipe shelf is a recipe-saving app that turns recipe links into a clean, structured cookbook entry.

In the current version, the product is focused on one core job:

- save a recipe from a URL
- extract the important cooking content
- present it as a readable recipe with a photo, summary, ingredients, and steps

The current experience is built around **Instagram recipe links** and **cooking blog pages**.

## Who it is for

Recipe shelf is for people who discover recipes online and want one simple place to keep them in a cleaner format.

Typical users:

- people collecting recipes from Instagram
- people saving recipes from food blogs
- people who want a personal recipe shelf instead of revisiting messy source pages

## Functional features

### 1. Add a recipe from a link

Users can paste a recipe URL into the main form and save it to the app.

What matters to the user:

- the app accepts valid `http` and `https` links
- the recipe appears in the app immediately after submission
- the user is taken straight to that recipe’s detail page

### 1a. Add a recipe from a photo or screenshot

Users can upload a photo or screenshot of a recipe (e.g. a cookbook page, handwritten card, or social media post) from the add dialog, or paste an image from the clipboard while the dialog is open.

What matters to the user:

- JPEG, PNG, and WebP images up to 10 MB are accepted
- the recipe appears immediately and is processed like a link-based recipe
- uploading the exact same image again reopens the existing recipe
- "View original" opens the uploaded image

### 2. Support for two source types

The current product recognizes two practical source categories:

- Instagram recipe links
- blog-based recipe pages

This is the active product scope today.

### 3. Automatic duplicate protection

If the same recipe link is submitted more than once, the app does not create a second copy of that recipe.

From the user’s point of view:

- repeated submissions reopen the existing saved recipe
- links that only differ by tracking parameters or fragments are still treated as the same source

### 4. Recipe shelf on the home page

All saved recipes are shown on the main page in a visual list.

Each recipe card shows:

- current status
- source type
- title, when available
- short summary, when available
- image, when available
- save date
- link to the original source
- action to open the saved recipe
- action to delete the recipe

Recipes are shown with the newest saved first.

### 5. Clear processing status

Recipes move through visible states so the user knows what is happening:

- **Queued** — the recipe was saved and is waiting to be processed
- **Processing** — the recipe is being turned into structured content
- **Ready** — the recipe is available in final form
- **Failed** — extraction did not succeed

This allows the app to feel responsive even when the final recipe is not ready yet.

### 6. Structured recipe detail page

Each saved recipe has its own detail page.

When processing succeeds, the page can show:

- recipe title
- summary
- main image
- ingredient list
- step-by-step instructions
- original source URL
- source label such as Instagram or blog
- source/site information when available
- extraction date when available

### 7. Useful partial state while waiting

Even before extraction finishes, the recipe detail page is still useful.

The user can:

- see that the recipe has been saved
- track whether it is queued or processing
- open the original source page
- keep the item in the shelf while waiting for the final structured version

### 8. Failure feedback and retry

If the app cannot extract the recipe successfully, the detail page shows that the extraction failed.

The user can:

- see an error message
- retry extraction from the same saved recipe

This keeps failed imports recoverable instead of forcing the user to start over manually.

### 9. Delete a recipe

Users can delete recipes from:

- the recipe list
- the recipe detail page

Deletion requires confirmation and permanently removes the recipe from the app.

### 10. Missing recipe handling

If a user opens a recipe page that does not exist anymore, the app shows a dedicated “recipe not found” screen and provides a way back to the full recipe list.

## In-scope product definition

The current project is in scope for:

- saving recipes from supported web links
- keeping a single recipe shelf of saved items
- showing import progress clearly
- turning supported sources into structured recipes
- letting users review the final recipe in a clean format
- letting users retry failed imports
- letting users remove recipes they no longer want

## Out of scope

The current project does **not** include:

- manual recipe creation
- editing recipe title, summary, ingredients, or steps by hand
- user accounts or separate per-user libraries
- favorites, folders, tags, or collections
- search, filtering, or custom sorting
- meal planning
- shopping lists
- ratings, reviews, comments, or social interactions
- recipe sharing flows
- printing or export features
- nutrition tracking
- timers, servings scaling, or unit conversion
- importing from PDFs, videos, or pasted plain text (photos and screenshots are supported, see 1a)
- broad support for any web page outside the current Instagram/blog focus

## User stories

1. **As a home cook,** I want to paste a recipe link so I can save it without copying the whole recipe manually.
2. **As a recipe collector,** I want the app to avoid duplicates so my shelf stays clean.
3. **As a user,** I want to see a recipe immediately after saving it so I know the link was accepted.
4. **As a user,** I want to track whether a recipe is queued, processing, ready, or failed so I understand what is happening.
5. **As a user,** I want a clean recipe view with ingredients and steps so I do not have to read the original source page every time.
6. **As a user,** I want quick access to the original source so I can check the original context whenever I need it.
7. **As a user,** I want to retry a failed import so I do not need to create a new entry for the same recipe.
8. **As a user,** I want to delete recipes I no longer need so my recipe shelf stays relevant.

## Test cases

| ID    | Scenario                                                                      | Expected result                                                                                                          |
| ----- | ----------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------ |
| TC-01 | User submits a valid Instagram recipe URL                                     | A new recipe is saved, appears in the shelf, and opens on its detail page with status **Queued** or **Processing**       |
| TC-02 | User submits a valid cooking blog recipe URL                                  | A new recipe is saved and later becomes a structured recipe with title, ingredients, and steps when extraction succeeds  |
| TC-03 | User submits an invalid URL                                                   | The app rejects the submission and shows a clear validation error                                                        |
| TC-04 | User submits a URL that was already saved                                     | The app reuses the existing recipe instead of creating a duplicate                                                       |
| TC-05 | User submits the same source with tracking parameters or a URL fragment added | The app still treats it as the same recipe and avoids duplication                                                        |
| TC-06 | A recipe is still waiting to finish                                           | The recipe card and detail page show a visible waiting status instead of pretending the recipe is ready                  |
| TC-07 | Extraction succeeds                                                           | The recipe detail page shows a clean final view with recipe title, summary, image when available, ingredients, and steps |
| TC-08 | User wants to verify the original source                                      | The user can open the original URL from the recipe card and the recipe detail page                                       |
| TC-09 | Extraction fails                                                              | The recipe detail page shows **Failed**, displays an error message, and offers a retry action                            |
| TC-10 | User retries a failed recipe                                                  | The recipe returns to **Queued** and starts processing again                                                             |
| TC-11 | User deletes a recipe from the shelf or detail page                           | The app asks for confirmation and removes the recipe permanently after confirmation                                      |
| TC-12 | User opens a deleted or missing recipe link                                   | The app shows a “recipe not found” screen with a path back to the main list                                              |

## Product summary

Recipe shelf v1 is a focused recipe-ingestion product, not a full kitchen management platform. Its job is simple and valuable: **take supported recipe links and turn them into a clean saved recipe library**.

## Implementation requirements

- frontend should be minimalistic, with as little JS and CSS as possible
- all the server code should be build with golang
- the project should run on docker with docker-compose
- use LLM (Gemini via api) to extract the important cooking content from recipes, pass as little content as pissible to the LLM to limit usage

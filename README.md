This is a application, called petits-plats.app, written in GO, that helps you plan your meal for the week by suggesting meals
from various customisable criterias.

The user interacts with the application throught a web page.
The application uses dishes.yml and parameters.yml as configuration files.

The user will have to initialy set global parameters (defined in parameters.yml) like time,
complexity, budget and healthiness:
- time = Amount of time required for meals from "1" (fast) to "10" (slow). Default value is "5".
- complexity = Complexity level to get or make the meals from "1" (low) to "10" (high). Default
value is 5.
- budget = Budget level depending on the price of the meals from "1" (cheap) to "10" (expensive).
Default value is 5.
- healthiness = Healthiness level of meals from "1" (low) to 10 (high). Default value is "6".
- seasonal = Should the meals be seasonal or not, "yes" or "no". Default value is "yes".

The main functionality of the application is to suggest meals (defined in dishes.yml) for a specific
number of Lunch and Dinner (User's inputs needed) based on the history tracked scores (time,
complexity, budget, healthiness) and the global guidance. Meals should be seasonal depending on the
global parameters.

The history tracked scores should be balanced over 3 weeks (21 Lunches + 21 Dinners), which gives
some rooms for adjustment and meeting the global guidance (total tracked scores should be equal to
global guidance).

The same meal can not be suggest twice in the last 7 days. The max appeareance of meals every 2
weeks is controlled by maxSomething2week. The total occurence of meals should be balanced as much
as possible, except for recurrent meals, which could be present every week, every 2 weeks or every
month. Vegetarian meals are prefered, and can have an higher occurence than other meals.

Some meals (maindish) require a side dish to be complete. Side dishes can't be suggested alone.

Some user's favorite meal (star: yes), can occure more often than non favorite meal (star: no)
